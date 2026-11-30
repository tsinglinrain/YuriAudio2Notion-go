// simulate 模拟 Notion 按钮点击，向本地 webhook server 发送 POST 请求。
// 用于本地调试，无需部署到服务器也无需 Notion 按钮。
//
// 用法：
//
//	go run ./cmd/simulate <endpoint> <json_file>
//	go run ./cmd/simulate /webhook-album payload.json
//	go run ./cmd/simulate /webhook-audio cmd/simulate/notion_webhook_info.example.json
//
// 示例 payload 里的 Notion ID 都是占位符；本地调试时复制一份为
// cmd/simulate/notion_webhook_info.json（已 gitignore）并填入真实 page ID。
//
// 从 .env 读取 API_KEY 和 PORT（缺省 5050）。
package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: simulate <endpoint> <json_file>")
		fmt.Fprintln(os.Stderr, "  endpoint:  /webhook-album | /webhook-album-update | /webhook-audio | /webhook-audio-update | /webhook-debug")
		fmt.Fprintln(os.Stderr, "  json_file: Notion webhook payload JSON 文件路径")
		fmt.Fprintln(os.Stderr, "\nexample:")
		fmt.Fprintln(os.Stderr, "  go run ./cmd/simulate /webhook-album cmd/simulate/notion_webhook_info.example.json")
		os.Exit(1)
	}
	endpoint := os.Args[1]
	jsonFile := os.Args[2]

	_ = godotenv.Load()

	port := os.Getenv("PORT")
	if port == "" {
		port = "5050"
	}
	apiKey := os.Getenv("API_KEY")

	raw, err := os.ReadFile(jsonFile)
	if err != nil {
		log.Fatalf("read %s: %v", jsonFile, err)
	}

	url := "http://localhost:" + port + endpoint
	log.Printf("POST %s (%d bytes)", url, len(raw))

	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		log.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("YURI-API-KEY", apiKey)
		log.Printf("using API key: %s...", apiKey[:min(8, len(apiKey))])
	} else {
		log.Print("warning: API_KEY not set, request may be rejected")
	}

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		log.Fatalf("HTTP %d: %s", resp.StatusCode, body)
	}
	log.Printf("HTTP %d: %s", resp.StatusCode, body)
}
