// sync_probe 把 fanjiao + notion 两条链路串起来端到端验证。
// 用法：go run ./cmd/sync_probe <audio_id> <page_id>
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
	if len(os.Args) < 4 {
		log.Fatalf("usage: sync_probe <album_id> <audio_id> <page_id>")
	}
	albumID := os.Args[1]
	audioID := os.Args[2]
	pageID := os.Args[3]

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	fjClient := fanjiao.New(cfg)
	fjService := fanjiao.NewService(fjClient)
	notionClient := notion.New(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pkg, err := fjService.FetchAudioPackage(ctx, albumID, audioID)
	if err != nil {
		log.Fatalf("fetch fanjiao: %v", err)
	}
	log.Printf("fanjiao ok: audio=%q  episodes=%q tags=%q",
		pkg.Audio.Name, pkg.Description.Singer[0], pkg.Description.Composer[0])

	// 上传 cover (best-effort)
	var coverID string
	if pkg.Audio.Cover != "" {
		coverID, err = notionClient.UploadFileFromURL(ctx, pkg.Audio.Cover, pkg.Audio.Name+"_cover")
		if err != nil {
			log.Printf("upload audio cover failed: %v (continuing)", err)
		} else {
			log.Printf("uploaded audio cover, file_upload_id=%s", coverID)
		}
	}

	props := notion.BuildAudioProperties(pkg, coverID)
	if err := notionClient.UpdatePage(ctx, pageID, props); err != nil {
		log.Fatalf("update notion: %v", err)
	}
	log.Printf("notion ok: synced %d properties to page %s", len(props), pageID)
}
