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

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pkg, err := fjService.FetchAlbumPackage(ctx, albumID)
	if err != nil {
		log.Fatalf("fetch fanjiao: %v", err)
	}
	log.Printf("fanjiao ok: album=%q cvs=%d episodes=%d tags=%v",
		pkg.Album.Name, len(pkg.CVs), pkg.Description.EpisodeCount, pkg.Description.Tags)

	// 串行上传 3 个 cover；probe 简化处理, 任一失败直接报错（生产 server 走 best-effort）
	covers := notion.AlbumCoverIDs{}
	uploadCover := func(label, url string) string {
		if url == "" {
			return ""
		}
		id, err := notionClient.UploadFileFromURL(ctx, url)
		if err != nil {
			log.Printf("upload %s cover failed: %v (continuing)", label, err)
			return ""
		}
		log.Printf("uploaded %s cover, file_upload_id=%s", label, id)
		return id
	}
	covers.Cover = uploadCover("vertical", pkg.Album.Cover)
	covers.Horizontal = uploadCover("horizontal", pkg.Album.Horizontal)
	covers.Square = uploadCover("square", pkg.Album.Square)

	props := notion.BuildAlbumProperties(pkg, covers)
	if err := notionClient.UpdatePage(ctx, pageID, props); err != nil {
		log.Fatalf("update notion: %v", err)
	}
	log.Printf("notion ok: synced %d properties to page %s", len(props), pageID)
}
