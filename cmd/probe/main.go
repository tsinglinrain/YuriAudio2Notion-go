// probe 是一个本地调试小工具：直接调用 Fanjiao API 并把响应打印到 stdout。
// 用法：go run ./cmd/probe <album_id>
//
// 目的是在还没接上 Notion / webhook 的阶段，单独验证 Fanjiao 客户端。
package main

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notion"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notionfields"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatalf("usage: notion_probe <page_id>")
	}
	pageID := os.Args[1]

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	client := notion.New(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 用当前 Unix 时间戳作为 "播放" 值——每次跑都不同，方便肉眼确认。
	now := float64(time.Now().Unix())

	props := notion.Properties{
		string(notionfields.AlbumPlay): notion.Number(now),
		string(notionfields.AlbumTags): notion.MultiSelect([]string{"probe-test", "go-rewrite"}),
	}

	if err := client.UpdatePage(ctx, pageID, props, "🎧"); err != nil {
		log.Fatalf("update page: %v", err)
	}
	log.Printf("ok: set 播放=%.0f and Tags=[probe-test, go-rewrite] for page %s", now, pageID)
}
