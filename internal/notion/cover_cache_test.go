package notion

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// 这组测试不碰 Upload 路径 (那要走 HTTP), 只测持久化部分:
// NewCoverCache 的 3 种启动场景 + Get/Set/Delete + atomic flush + canonicalizeURL.
//
// 不需要真 *Client——Get/Set/Delete/Len 都不解引用 client. 测 Upload 得做 mock,
// 留给以后用 httptest.Server 写.

// newTestCache 是测试用的 fixture: 在 t.TempDir() 下创建一个空 cache.
// 用 t.Helper() 让失败时报告调用方的行号, 而不是 helper 内部.
func newTestCache(t *testing.T) (*CoverCache, string) {
	t.Helper()
	dir := t.TempDir() // testing 包自动 cleanup 这个目录
	path := filepath.Join(dir, "cover_cache.json")
	c, err := NewCoverCache(nil, path) // client=nil 安全, 这些路径不走 Upload
	if err != nil {
		t.Fatalf("NewCoverCache: %v", err)
	}
	return c, path
}

// ── NewCoverCache 的 3 种启动场景 ────────────────────────────────────────

func TestNewCoverCache_FileMissing(t *testing.T) {
	// 第一次跑, 文件还没有——应该返回空 cache, 不报错
	c, _ := newTestCache(t)
	if c.Len() != 0 {
		t.Errorf("Len = %d, want 0", c.Len())
	}
}

func TestNewCoverCache_EmptyFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := NewCoverCache(nil, path)
	if err != nil {
		t.Fatalf("NewCoverCache: %v", err)
	}
	if c.Len() != 0 {
		t.Errorf("Len = %d, want 0", c.Len())
	}
}

func TestNewCoverCache_LoadExisting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	seed := map[string]string{
		"https://x.com/a": "id-1",
		"https://x.com/b": "id-2",
	}
	data, _ := json.Marshal(seed)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := NewCoverCache(nil, path)
	if err != nil {
		t.Fatalf("NewCoverCache: %v", err)
	}
	if c.Len() != 2 {
		t.Errorf("Len = %d, want 2", c.Len())
	}
	if id, ok := c.Get("https://x.com/a"); !ok || id != "id-1" {
		t.Errorf("Get(a) = (%q,%v), want (id-1, true)", id, ok)
	}
}

func TestNewCoverCache_MalformedJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := NewCoverCache(nil, path)
	if err == nil {
		t.Error("expected error on malformed JSON, got nil")
	}
}

// ── Get / Set / Delete 基本路径 ───────────────────────────────────────────

func TestSet_Get_Delete(t *testing.T) {
	c, _ := newTestCache(t)

	if err := c.Set("url1", "id1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	id, ok := c.Get("url1")
	if !ok || id != "id1" {
		t.Errorf("Get(url1) = (%q,%v), want (id1, true)", id, ok)
	}

	if err := c.Delete("url1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := c.Get("url1"); ok {
		t.Errorf("Get(url1) after Delete should return ok=false")
	}
}

// ── 原子写入: Set 后磁盘内容 + .tmp 已被清理 ──────────────────────────────

func TestSet_PersistsAtomically(t *testing.T) {
	c, path := newTestCache(t)
	const url = "https://x.com/img?w=300"
	const id = "upload-abc"

	if err := c.Set(url, id); err != nil {
		t.Fatalf("Set: %v", err)
	}

	// 1) 磁盘上的内容是合法 JSON, 能反序列化回原始 map
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var got map[string]string
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("disk content not valid JSON: %v", err)
	}
	want := map[string]string{url: id}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("disk content = %#v, want %#v", got, want)
	}

	// 2) .tmp 文件应该已经被 rename 掉, 不残留
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf(".tmp file should be gone after rename, stat err = %v", err)
	}
}

// ── canonicalizeURL: pure function, 表驱动 ───────────────────────────────

func TestCanonicalizeURL(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"带 query 截断", "https://static.rela.me/Fxxx?imageMogr2/crop/300x", "https://static.rela.me/Fxxx"},
		{"无 query 原样返回", "https://x.com/a", "https://x.com/a"},
		{"空串", "", ""},
		{"以 ? 开头 → 返回空", "?starts=with", ""},
		{"多个 ? 只切第一个", "only?one?question", "only"},
		{"http:// 升级为 https://", "http://static.rela.me/img.png", "https://static.rela.me/img.png"},
		{"http:// + query 同时处理", "http://x.com/a?b=c", "https://x.com/a"},
		{"https:// 原样保持", "https://x.com/a", "https://x.com/a"},
		{"https 前缀不被误升级", "https://x.com/a", "https://x.com/a"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canonicalizeURL(tc.in); got != tc.want {
				t.Errorf("canonicalizeURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
