package notion

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Session 2 主题: PATCH/POST body 形状断言 + file_upload 轮询的状态机测试.
//
// 套路同 fanjiao/client_test.go: httptest.NewServer 起 fake Notion,
// Client.baseURL 字段指过去. 新学到的招式:
//   1. 读 request body 解 JSON → reflect.DeepEqual 比对 map[string]any 期望形状
//   2. handler 内部用闭包变量当"调用次数计数器", 模拟服务端状态变化
//   3. 轮询循环的退出条件全部测到, 不依赖 time.Sleep(uploadPollInterval)

// newTestNotionClient: 同包构造, 把 baseURL 指向 fake server.
// token / dataSourceID 给固定值便于断言.
func newTestNotionClient(srvURL string) *Client {
	return &Client{
		httpClient:   &http.Client{Timeout: 2 * time.Second},
		baseURL:      srvURL,
		token:        "test-token",
		dataSourceID: "test-data-source-id",
	}
}

// readJSONBody: handler 内部解 r.Body 为 map[string]any. 失败直接 t.Fatal.
func readJSONBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	defer r.Body.Close()
	var got map[string]any
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return got
}

// assertStandardHeaders: 三个 header 每个 Notion 请求必带, 集中查一次.
func assertStandardHeaders(t *testing.T, r *http.Request, wantToken string) {
	t.Helper()
	if got := r.Header.Get("Authorization"); got != "Bearer "+wantToken {
		t.Errorf("Authorization = %q, want Bearer %s", got, wantToken)
	}
	if got := r.Header.Get("Notion-Version"); got != notionVersion {
		t.Errorf("Notion-Version = %q, want %s", got, notionVersion)
	}
	if got := r.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
}

// ── UpdatePage: PATCH /pages/{id} + body 形状 + 默认 emoji ─────────────

func TestUpdatePage_Success(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotBody   map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotBody = readJSONBody(t, r)
		assertStandardHeaders(t, r, "test-token")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	props := Properties{"Name": Title("hello")}
	if err := c.UpdatePage(context.Background(), "page-123", props, ""); err != nil {
		t.Fatalf("UpdatePage: %v", err)
	}

	if gotMethod != http.MethodPatch {
		t.Errorf("method = %s, want PATCH", gotMethod)
	}
	if gotPath != "/pages/page-123" {
		t.Errorf("path = %q, want /pages/page-123", gotPath)
	}

	// body 形状 = {icon: {type:emoji, emoji:🎧}, properties: {Name: Title(...)}}
	// reflect.DeepEqual 对 map[string]any 友好, 但 number 一律是 float64,
	// 这里只有 string 嵌套 map, 比较安全.
	wantBody := map[string]any{
		"icon": map[string]any{"type": "emoji", "emoji": "🎧"},
		"properties": map[string]any{
			"Name": map[string]any{
				"title": []any{
					map[string]any{
						"text": map[string]any{"content": "hello"},
					},
				},
			},
		},
	}
	if !reflect.DeepEqual(gotBody, wantBody) {
		t.Errorf("body = %#v\nwant   %#v", gotBody, wantBody)
	}
}

func TestUpdatePage_CustomEmoji(t *testing.T) {
	// 验证 emoji 参数非空时不走默认分支
	var gotIcon map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readJSONBody(t, r)
		gotIcon = body["icon"].(map[string]any)
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	if err := c.UpdatePage(context.Background(), "p", Properties{}, "🎵"); err != nil {
		t.Fatalf("UpdatePage: %v", err)
	}
	if gotIcon["emoji"] != "🎵" {
		t.Errorf("emoji = %v, want 🎵", gotIcon["emoji"])
	}
}

// ── CreatePage: POST /pages + parent 字段 ──────────────────────────────

func TestCreatePage_Success(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotBody   map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotBody = readJSONBody(t, r)
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	if err := c.CreatePage(context.Background(), Properties{}, ""); err != nil {
		t.Fatalf("CreatePage: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if gotPath != "/pages" {
		t.Errorf("path = %q, want /pages", gotPath)
	}

	parent, ok := gotBody["parent"].(map[string]any)
	if !ok {
		t.Fatalf("parent field missing or wrong type: %#v", gotBody["parent"])
	}
	if parent["data_source_id"] != "test-data-source-id" {
		t.Errorf("parent.data_source_id = %v, want test-data-source-id", parent["data_source_id"])
	}
}

// ── do: 4xx 错误带 body snippet ────────────────────────────────────────

func TestDo_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"object":"error","status":400,"code":"validation_error","message":"page id invalid"}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	err := c.UpdatePage(context.Background(), "bad-id", Properties{}, "")
	if err == nil {
		t.Fatal("want error, got nil")
	}
	// error 应当含: status=400, body 里的 message
	got := err.Error()
	for _, sub := range []string{"status=400", "page id invalid"} {
		if !strings.Contains(got, sub) {
			t.Errorf("err %q missing substring %q", got, sub)
		}
	}
}

// ── CreateFileUpload: POST /file_uploads, body 形状 + 解析响应 ─────────

func TestCreateFileUpload_Success(t *testing.T) {
	var (
		gotMethod string
		gotPath   string
		gotBody   map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotBody = readJSONBody(t, r)
		_, _ = io.WriteString(w, `{"id":"fu-123","status":"pending","filename":"cover.png"}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	fu, err := c.CreateFileUpload(context.Background(), "https://cdn.example/x.png", "cover.png")
	if err != nil {
		t.Fatalf("CreateFileUpload: %v", err)
	}

	if gotMethod != http.MethodPost || gotPath != "/file_uploads" {
		t.Errorf("method/path = %s %s", gotMethod, gotPath)
	}
	want := map[string]any{
		"mode":         "external_url",
		"filename":     "cover.png",
		"external_url": "https://cdn.example/x.png",
	}
	if !reflect.DeepEqual(gotBody, want) {
		t.Errorf("body = %#v, want %#v", gotBody, want)
	}

	if fu.ID != "fu-123" || fu.Status != "pending" || fu.Filename != "cover.png" {
		t.Errorf("FileUpload = %#v", fu)
	}
}

// ── RetrieveFileUpload: GET /file_uploads/{id} ────────────────────────

func TestRetrieveFileUpload_Success(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = io.WriteString(w, `{"id":"fu-X","status":"uploaded"}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	fu, err := c.RetrieveFileUpload(context.Background(), "fu-X")
	if err != nil {
		t.Fatalf("RetrieveFileUpload: %v", err)
	}
	if gotPath != "/file_uploads/fu-X" {
		t.Errorf("path = %q", gotPath)
	}
	if fu.Status != "uploaded" {
		t.Errorf("status = %q, want uploaded", fu.Status)
	}
}

// ── WaitForFileUpload: 三种退出条件全部覆盖, 不依赖 3s poll interval ─

func TestWaitForFileUpload_Uploaded(t *testing.T) {
	// 第一次查询直接返 "uploaded" → 立即退出, 不进 select 不 sleep.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"id":"fu-1","status":"uploaded"}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	fu, err := c.WaitForFileUpload(context.Background(), "fu-1")
	if err != nil {
		t.Fatalf("WaitForFileUpload: %v", err)
	}
	if fu.Status != "uploaded" {
		t.Errorf("status = %q", fu.Status)
	}
}

func TestWaitForFileUpload_Failed(t *testing.T) {
	// 返回 failed + FileImportResult.Error.Message → 错误信息含该 message.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{
			"id":"fu-2","status":"failed",
			"file_import_result":{
				"type":"error",
				"error":{"type":"import","code":"download_error","message":"could not fetch external_url"}
			}
		}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	_, err := c.WaitForFileUpload(context.Background(), "fu-2")
	if err == nil {
		t.Fatal("want error, got nil")
	}
	if !strings.Contains(err.Error(), "could not fetch external_url") {
		t.Errorf("err = %q, want substring 'could not fetch external_url'", err.Error())
	}
}

func TestWaitForFileUpload_PendingCtxCancel(t *testing.T) {
	// 服务端永远 pending; ctx 100ms 超时 → select 选中 deadlineCtx.Done(),
	// 不会傻等 3s poll interval. 这就是测出"轮询路径 + ctx 退出"的招式.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"id":"fu-3","status":"pending"}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestNotionClient(srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := c.WaitForFileUpload(ctx, "fu-3")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("want ctx error, got nil")
	}
	if !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("err = %q, want substring 'context deadline exceeded'", err.Error())
	}
	// 不应该跑满 3s poll interval——验证 select 真在监听 ctx
	if elapsed > 1*time.Second {
		t.Errorf("elapsed = %v, want < 1s (select should pick ctx.Done(), not poll interval)", elapsed)
	}
}
