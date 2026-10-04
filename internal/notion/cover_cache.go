// cover_cache.go 把"已上传 cover URL → Notion file_upload_id"的映射持久化到本地 JSON,
// 避免每次 sync 都重传同一张图. 这不仅是性能优化, 更是资源卫生:
//   - Notion integration **不能删除** file_upload_id
//   - Notion **不会自动清理** 失败/废弃的上传
// 不缓存 = 每次 sync 创建 3 个孤儿 file_upload_id, 永久占用 integration 存储空间.
//
// 流程 (Upload 方法):
//   1. URL 标准化——去掉 ?xxx query params (Fanjiao imageMogr2 是降分辨率 transformer,
//      去掉得到全分辨率原图; 同一原图不同 transform 共享一个缓存条目)
//   2. 查缓存 → 命中就调 RetrieveFileUpload 校验 status=="uploaded"
//      - 仍有效 → 返回缓存 ID
//      - 已失效 → 清缓存, 落到步骤 3
//   3. 缓存未命中 / 失效 → 走 client.UploadFileFromURL 真上传
//   4. 上传成功 → 写入缓存, 同步刷盘
package notion

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"golang.org/x/sync/singleflight"
)

// CoverCache 是 url → file_upload_id 的并发安全持久化缓存.
type CoverCache struct {
	mu      sync.RWMutex
	entries map[string]string // canonicalURL → file_upload_id
	path    string            // 持久化文件路径
	client  *Client           // 用于 validate (RetrieveFileUpload) 和 fallback upload

	// sf 按 canonical URL 折叠并发上传. 不加这条, 两个 goroutine 同时 Upload 同一张
	// 图都会 cache miss → 都调 UploadFileFromURL → Notion 给出两个 file_upload_id,
	// 缓存只留后写入的那个, 前一个**永久孤儿在 integration 存储里** (Notion 不允许
	// integration 删 file_upload, 也不会自动 GC). 缓存设计本就是为了防止这种泄漏,
	// 漏掉并发去重等于自废武功.
	sf singleflight.Group
}

// NewCoverCache 构造 CoverCache: 加载现有 JSON 文件 (不存在时算空 cache).
//
// 文件格式: 一个 map[string]string 直接 JSON, 形如:
//
//	{"https://static.rela.me/Fxxx": "34f99f72-bada-...", ...}
func NewCoverCache(client *Client, path string) (*CoverCache, error) {
	c := &CoverCache{
		entries: make(map[string]string),
		path:    path,
		client:  client,
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return c, nil // 第一次跑, 还没文件——返回空 cache
		}
		return nil, fmt.Errorf("read cache file %s: %w", path, err)
	}
	if len(data) == 0 {
		return c, nil // 空文件也当空 cache
	}
	if err := json.Unmarshal(data, &c.entries); err != nil {
		return nil, fmt.Errorf("decode cache file %s: %w", path, err)
	}
	return c, nil
}

// Upload 是缓存的主入口: 给一个原始 srcURL, 拿到 file_upload_id (从缓存或新上传).
//
// baseName 是不带扩展名的文件名 (如 "神龛第二季_cover"), 仅在需要真上传时使用——
// 缓存命中时不上传也就不需要 filename, baseName 被忽略.
//
// 失败时返回 ("", err); 调用方决定是否 best-effort 处理.
//
// 并发同 URL 安全: 全身用 c.sf.Do(canonical, ...) 包了一层, 同一时刻同一 URL 最多
// 一个 goroutine 真跑函数体, 其它等待并共享结果——避免重复上传产生孤儿 file_upload_id.
// 不同 URL 互不阻塞.
func (c *CoverCache) Upload(ctx context.Context, srcURL, baseName string) (string, error) {
	canonical := canonicalizeURL(srcURL)

	// singleflight.Do 的 fn 返回 any——这里固定 string. shared 标志我们用不上 (debug 时
	// 可以观察"几次调用合并到一次"), _ 掉.
	v, err, _ := c.sf.Do(canonical, func() (any, error) {
		// 1. cache hit?
		if id, ok := c.Get(canonical); ok {
			// 2. 校验 ID 仍然有效——避免用过期 ID 导致后面 PATCH 400
			if fu, err := c.client.RetrieveFileUpload(ctx, id); err == nil && fu.Status == "uploaded" {
				slog.DebugContext(ctx, "cover cache hit", "url", canonical, "id", id)
				return id, nil
			}
			// ID 失效了 (status != uploaded 或查询出错): 清缓存, 走真上传
			slog.InfoContext(ctx, "cover cache entry invalidated, re-uploading",
				"url", canonical, "stale_id", id)
			_ = c.Delete(canonical) // best-effort, 失败也继续
		}

		// 3. 缓存 miss / 失效——真上传
		id, err := c.client.UploadFileFromURL(ctx, canonical, baseName)
		if err != nil {
			return "", err
		}

		// 4. 写缓存——失败时 warn 但不影响返回 (cache 是性能优化, 不是关键路径)
		if err := c.Set(canonical, id); err != nil {
			slog.WarnContext(ctx, "save cover cache failed", "err", err)
		}
		return id, nil
	})
	if err != nil {
		return "", err
	}
	return v.(string), nil
}

// Get 查缓存. 第二个返回值是常见的 (T, ok bool) 模式——见 learning.md 分层与职责.
func (c *CoverCache) Get(url string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	id, ok := c.entries[url]
	return id, ok
}

// Set 写缓存并立即同步到磁盘.
func (c *CoverCache) Set(url, fileUploadID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[url] = fileUploadID
	return c.flushLocked()
}

// Delete 删条目并立即刷盘.
func (c *CoverCache) Delete(url string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, url)
	return c.flushLocked()
}

// Len 返回当前条目数 (debug / 监控用).
func (c *CoverCache) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

// flushLocked 把 entries 写到磁盘. 调用方必须已持有 c.mu.Lock.
//
// 用 ".tmp + rename" 原子写: 先写到临时文件, 再 rename 覆盖原文件. 这样进程在
// 写中途挂掉, 原文件还是上次的有效内容, 不会留下半截损坏的 JSON.
func (c *CoverCache) flushLocked() error {
	data, err := json.MarshalIndent(c.entries, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal cache: %w", err)
	}
	tmp := c.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write tmp file: %w", err)
	}
	// rename 在 POSIX 是原子操作, Windows 也基本保证 (NTFS).
	if err := os.Rename(tmp, c.path); err != nil {
		return fmt.Errorf("rename tmp to %s: %w", c.path, err)
	}
	return nil
}

// canonicalizeURL 把 Fanjiao CDN URL 标准化, 这条 URL 也是缓存 key:
//  1. 去掉 "?" 之后的所有 query params——它们是 imageMogr2/crop/format 等 transformer,
//     砍掉后是全分辨率原图.
//  2. http:// → https:// 强制升级——同一张图无论用什么 scheme 都映射到同一个 key,
//     避免 http/https 各占一份缓存. Notion 拉外链也更稳.
func canonicalizeURL(rawURL string) string {
	// strings.Cut 比 IndexByte+slice 更简洁:
	// before, _, _ := Cut(s, sep) 直接返回 sep 前的部分;
	// sep 不存在时 before == s, 行为完全一致.
	before, _, _ := strings.Cut(rawURL, "?")
	if rest, ok := strings.CutPrefix(before, "http://"); ok {
		before = "https://" + rest
	}
	return before
}
