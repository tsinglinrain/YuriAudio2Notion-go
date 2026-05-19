// sync_probe 把 fanjiao + notion 两条链路串起来端到端验证。
// 用法：go run ./cmd/sync_probe <album_id> <page_id>
//
// 会做：
//  1. 从 Fanjiao 并发拉 Album + CV，本地跑 description 解析
//  2. 映射成 Notion properties
//  3. PATCH 到指定 Notion 页面
package main

import (
	"context"
	"log"
	"os"
	"sync"
	"time"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notion"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatalf("usage: sync_probe <album_id> <page_id>")
	}
	albumID := os.Args[1]
	pageID := os.Args[2]

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	fjClient := fanjiao.New(cfg)
	fjService := fanjiao.NewService(fjClient)
	notionClient := notion.New(cfg)

	// 共用 server 同款 cover cache 文件——重复跑 probe 时直接命中, 不重传.
	coverCache, err := notion.NewCoverCache(notionClient, "cover_cache.json")
	if err != nil {
		log.Fatalf("load cover cache: %v", err)
	}

	// ctx 90s: cover 首次上传每张 ~10-15s, 3 张并发后大约 15-20s,
	// 加上 fanjiao fetch + Notion UpdatePage, 给到 90s 是宽裕的兜底.
	// 缓存命中时整体 < 5s.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	pkg, err := fjService.FetchAlbumPackage(ctx, albumID)
	if err != nil {
		log.Fatalf("fetch fanjiao: %v", err)
	}
	log.Printf("fanjiao ok: album=%q cvs=%d episodes=%d tags=%v",
		pkg.Album.Name, len(pkg.CVs), pkg.Description.EpisodeCount, pkg.Description.Tags)

	// 并发上传 3 个 cover——和 server 端 uploadAlbumCovers 同款套路.
	// 任一失败 ID 留空, BuildAlbumProperties 看到空就不写该字段, 不阻塞其他更新.
	var (
		covers notion.AlbumCoverIDs
		wg     sync.WaitGroup
	)
	uploadCover := func(label, url, suffix string, dst *string) {
		defer wg.Done()
		if url == "" {
			return
		}
		baseName := pkg.Album.Name + suffix
		id, err := coverCache.Upload(ctx, url, baseName)
		if err != nil {
			log.Printf("upload %s cover failed: %v (continuing)", label, err)
			return
		}
		log.Printf("uploaded %s cover, file_upload_id=%s", label, id)
		*dst = id
	}
	wg.Add(3)
	go uploadCover("vertical", pkg.Album.Cover, "_cover", &covers.Cover)
	go uploadCover("horizontal", pkg.Album.Horizontal, "_horizontal", &covers.Horizontal)
	go uploadCover("square", pkg.Album.Square, "_square", &covers.Square)
	wg.Wait()

	props := notion.BuildAlbumProperties(pkg, covers)
	if err := notionClient.UpdatePage(ctx, pageID, props, "🎧"); err != nil {
		log.Fatalf("update notion: %v", err)
	}
	log.Printf("notion ok: synced %d properties to page %s", len(props), pageID)
}
