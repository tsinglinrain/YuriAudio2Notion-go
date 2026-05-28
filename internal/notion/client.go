package notion

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
)

const (
	defaultBaseURL = "https://api.notion.com/v1"
	notionVersion  = "2026-03-11" // Notion-Version header
)

// Client 是 Notion API 访问入口，并发安全，整个应用共用一个实例。
type Client struct {
	httpClient   *http.Client
	baseURL      string // 生产用 defaultBaseURL; 测试时指向 httptest server
	token        string
	dataSourceID string
}

// New 从 Config 构造 Client。
func New(cfg *config.Config) *Client {
	return &Client{
		httpClient:   &http.Client{Timeout: 60 * time.Second},
		baseURL:      defaultBaseURL,
		token:        cfg.NotionToken,
		dataSourceID: cfg.NotionDataSourceID,
	}
}

// SetBaseURL 覆盖 baseURL，仅用于测试（指向 httptest.Server）。
func (c *Client) SetBaseURL(url string) { c.baseURL = url }

// Properties 是 page properties 的集合：key 是 Notion 字段名（用 notionfields 常量），
// value 是 property.go 里构造器返回的那种 map。
type Properties map[string]any

// UpdatePage 更新现有页面的 properties + icon。emoji 空则用默认 🎧。
// icon 每次同步都重写——保持 Notion 库视觉一致, 不被偶发的手动改图标污染。
func (c *Client) UpdatePage(ctx context.Context, pageID string, props Properties, emoji string) error {
	if emoji == "" {
		emoji = "🎧"
	}
	body := map[string]any{
		"icon":       map[string]any{"type": "emoji", "emoji": emoji},
		"properties": props,
	}
	return c.do(ctx, http.MethodPatch, "/pages/"+pageID, body, nil)
}

// CreatePage 在当前 data source 下创建新页面。emoji 空则用默认 🎧。
func (c *Client) CreatePage(ctx context.Context, props Properties, emoji string) error {
	if emoji == "" {
		emoji = "🎧"
	}
	body := map[string]any{
		"parent":     map[string]any{"data_source_id": c.dataSourceID},
		"icon":       map[string]any{"type": "emoji", "emoji": emoji},
		"properties": props,
	}
	return c.do(ctx, http.MethodPost, "/pages", body, nil)
}

// do 是所有 Notion 请求共享的底层：序列化 body、加 header、发请求、按需解码响应。
// body 可为 nil（GET）；out 可为 nil（不关心响应体）。
func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal body: %w", err)
		}
		reader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Notion-Version", notionVersion)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		// Notion 的错误响应是 JSON，前 2KB 截断足够定位问题
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("notion %s %s status=%d: %s",
			method, path, resp.StatusCode, snippet)
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}
