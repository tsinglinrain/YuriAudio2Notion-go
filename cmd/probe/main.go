// probe 是一个本地调试小工具：直接调用 Fanjiao API 并把响应打印到 stdout。
// 用法：go run ./cmd/probe <album_id>
//
// 目的是在还没接上 Notion / webhook 的阶段，单独验证 Fanjiao 客户端。
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatalf("usage: probe <album_id>")
	}
	albumID := os.Args[1]
	audioID := os.Args[2]
	audioIDInt, _ := strconv.Atoi(audioID)

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	client := fanjiao.New(cfg)

	// 整个命令的硬超时，独立于 httpClient 内部超时。
	// 按 Ctrl+C 或超时都会通过 ctx 传到 HTTP 请求，请求会被取消。
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	data, err := client.FetchAlbum(ctx, albumID)
	if err != nil {
		log.Fatalf("fetch album: %v", err)
	}

	pretty, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		log.Fatalf("marshal response: %v", err)
	}
	fmt.Println(string(pretty))

	fmt.Println("--------------")
	// CV fetch
	cvs, err := client.FetchCV(ctx, albumID)
	if err != nil {
		log.Fatalf("fetch cv: %v", err)
	}

	pretty_cv, err := json.MarshalIndent(cvs, "", "  ")
	if err != nil {
		log.Fatalf("marshal response: %v", err)
	}
	fmt.Println(string(pretty_cv))

	audios, err := client.FetchAudios(ctx, albumID)
	audio, ok := fanjiao.FindAudio(audios, audioIDInt) // 需要再接一个 CLI 参数，strconv.Atoi 转 int
	if !ok {
		log.Fatalf("audio %d not found", audioIDInt)
	}
	pretty_audio, err := json.MarshalIndent(audio, "", "  ")
	if err != nil {
		log.Fatalf("marshal response: %v", err)
	}
	fmt.Println(string(pretty_audio))
}
