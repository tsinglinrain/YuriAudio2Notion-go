// Package fanjiao 封装对 Fanjiao API 的调用。
//
// 设计要点：
//   - 一个 Client 持有三个 baseURL（Album / CV / Audio）和共享的 *http.Client；
//     对应 Python 版的三个子 Client 共享一个 BaseFanjiaoClient。Go 用组合而非继承。
//   - 所有对外方法第一个参数是 ctx context.Context，用于取消与超时。
//   - sign 和 fetch 小写开头 = 包私有，不对外暴露。
package fanjiao

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
)

// Client 是 Fanjiao API 的访问入口。Client 内部是并发安全的
// （*http.Client 本身支持多 goroutine 并发调用），可以作为单例在整个应用复用。
type Client struct {
	httpClient *http.Client
	albumURL   string
	cvURL      string
	audioURL   string
	salt       string
}

// New 根据 Config 构造 Client。
func New(cfg *config.Config) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		albumURL:   cfg.FanjiaoBaseURL,
		cvURL:      cfg.FanjiaoCVBaseURL,
		audioURL:   cfg.FanjiaoAudioBaseURL,
		salt:       cfg.FanjiaoSalt,
	}
}

// FetchAlbum 获取专辑数据。
func (c *Client) FetchAlbum(ctx context.Context, albumID string) (*Album, error) {
	query := fmt.Sprintf("album_id=%s&audio_id=", albumID)

	var env envelope[Album]
	if err := c.fetch(ctx, c.albumURL, query, &env); err != nil {
		return nil, err
	}
	if env.Code != 0 {
		return nil, fmt.Errorf("fanjiao album code=%d message=%q", env.Code, env.Message)
	}
	return &env.Data, nil
}

// FetchCV 获取cv数据。
func (c *Client) FetchCV(ctx context.Context, albumID string) ([]CV, error) {
	query := fmt.Sprintf("album_id=%s&from=H5", albumID)

	var env envelope[CVList]
	if err := c.fetch(ctx, c.cvURL, query, &env); err != nil {
		return nil, err
	}
	if env.Code != 0 {
		return nil, fmt.Errorf("fanjiao cv code=%d message=%q", env.Code, env.Message)
	}
	return env.Data.CVs, nil
}

// FetchAudio 调用 /audio/web/data 接口一次拿到指定单集数据.
// 相比老接口"FetchAudios(albumID) → FindAudio(audioID)"两步走, 服务端直接按
// audio_id 过滤, 省一次往返 + 一次本地遍历.
func (c *Client) FetchAudio(ctx context.Context, albumID, audioID string) (*Audio, error) {
	query := fmt.Sprintf("album_id=%s&audio_id=%s", albumID, audioID)

	var env envelope[audioData]
	if err := c.fetch(ctx, c.audioURL, query, &env); err != nil {
		return nil, err
	}
	if env.Code != 0 {
		return nil, fmt.Errorf("fanjiao audio code=%d message=%q", env.Code, env.Message)
	}
	if len(env.Data.AudiosList) == 0 {
		return nil, fmt.Errorf("audio %s not found in album %s", audioID, albumID)
	}
	return &env.Data.AudiosList[0], nil
}

// sign 生成 Fanjiao 约定的请求签名：md5(query + salt) 的 32 位小写 hex。
func (c *Client) sign(query string) string {
	sum := md5.Sum([]byte(query + c.salt))
	return hex.EncodeToString(sum[:])
}

// fetch 是三类接口共享的底层逻辑：拼 URL、签名、发请求、把 body 解码进 out。
// out 必须是指向目标 struct（或 envelope）的指针，模仿 json.Unmarshal 的签名约定。
func (c *Client) fetch(ctx context.Context, baseURL, query string, out any) error {
	url := baseURL + "?" + query

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("signature", c.sign(query))
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	req.Header.Set("Origin", "https://www.rela.me")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("fanjiao API status %d: %s", resp.StatusCode, snippet)
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}
