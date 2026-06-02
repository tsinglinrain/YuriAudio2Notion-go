package fanjiao

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 整套 client 测试的核心模式: httptest.NewServer 起一个 ephemeral port 上的真 HTTP 服务,
// 把 Client 的 baseURL 指向它, 让客户端打到 fake server 上, 用同包访问构造 Client。
//
// 比 mock 库 (gomock / testify/mock) 简单一倍, 测的还是"真实的 HTTP 协议栈", 不是接口替换。

const testSalt = "TEST_SALT_42"

// newTestClient: 把 Client 三个 baseURL 都指向同一个 fake server。
// 直接 &Client{...}, 不走 New(*Config)——同包测试有访问 unexported 字段的权限,
// 不必假造一整套 *config.Config。httpClient.Timeout 给 2s, 防止测试 hang 死。
func newTestClient(srvURL string) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 2 * time.Second},
		albumURL:   srvURL,
		cvURL:      srvURL,
		audioURL:   srvURL,
		salt:       testSalt,
	}
}

// expectedSign 是测试侧独立实现的签名算法。
// 不直接调 client.sign 验证——若 client.sign 哪天写错, 用它自己算的结果"自证"等于
// 任何错都查不出。两套独立实现互证, 才是真断言。
func expectedSign(query string) string {
	sum := md5.Sum([]byte(query + testSalt))
	return hex.EncodeToString(sum[:])
}

// ── 单独测 sign: 同包测试可见 unexported 方法 ─────────────────────────

func TestSign(t *testing.T) {
	c := newTestClient("")
	const query = "album_id=12345&audio_id="
	got := c.sign(query)
	want := expectedSign(query)
	if got != want {
		t.Errorf("sign(%q) = %q, want %q", query, got, want)
	}
}

// ── FetchAlbum: happy path + 请求形状完整断言 ─────────────────────────

func TestFetchAlbum_Success(t *testing.T) {
	const respJSON = `{
		"code": 0,
		"message": "ok",
		"data": {
			"name": "测试专辑",
			"up_name": "测试 up",
			"ori_price": 100,
			"publish_date": "2025-01-01T00:00:00Z"
		}
	}`

	// 请求抓快照模式: handler 把 r 存进闭包变量, 测试主体在 client 返回后再断言。
	// 比 handler 内部 t.Errorf 更清晰——失败的断言和它属于的 Test* 函数对齐。
	var gotReq *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReq = r
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, respJSON)
	}))
	t.Cleanup(srv.Close) // t.Cleanup 比 defer srv.Close() 更语义化——testing 包认这是 cleanup

	c := newTestClient(srv.URL)
	album, err := c.FetchAlbum(context.Background(), "12345")
	if err != nil {
		t.Fatalf("FetchAlbum: %v", err)
	}

	// 1) 响应解析正确
	if album.Name != "测试专辑" {
		t.Errorf("Name = %q, want 测试专辑", album.Name)
	}
	if album.UpName != "测试 up" {
		t.Errorf("UpName = %q", album.UpName)
	}
	if album.Price != 100 {
		t.Errorf("Price = %d, want 100", album.Price)
	}

	// 2) 请求形状: method / query / signature / 静态 headers
	if gotReq.Method != http.MethodGet {
		t.Errorf("method = %s, want GET", gotReq.Method)
	}
	wantQuery := "album_id=12345&audio_id="
	if gotReq.URL.RawQuery != wantQuery {
		t.Errorf("query = %q, want %q", gotReq.URL.RawQuery, wantQuery)
	}
	if got, want := gotReq.Header.Get("signature"), expectedSign(wantQuery); got != want {
		t.Errorf("signature = %q, want %q", got, want)
	}
	if origin := gotReq.Header.Get("Origin"); origin != "https://www.rela.me" {
		t.Errorf("Origin = %q, want https://www.rela.me", origin)
	}
}

// ── FetchAlbum: 三种错路径, 表驱动 ────────────────────────────────────

func TestFetchAlbum_Errors(t *testing.T) {
	cases := []struct {
		name      string
		status    int
		respBody  string
		wantInErr string
	}{
		{
			name:      "业务码非 0",
			status:    http.StatusOK,
			respBody:  `{"code": 1001, "message": "album not found"}`,
			wantInErr: "code=1001",
		},
		{
			name:      "HTTP 500",
			status:    http.StatusInternalServerError,
			respBody:  "boom",
			wantInErr: "status 500",
		},
		{
			name:      "响应体非合法 JSON",
			status:    http.StatusOK,
			respBody:  "not json",
			wantInErr: "decode response",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.respBody)
			}))
			t.Cleanup(srv.Close)

			c := newTestClient(srv.URL)
			_, err := c.FetchAlbum(context.Background(), "12345")
			if err == nil {
				t.Fatal("want error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantInErr) {
				t.Errorf("err = %q, want substring %q", err.Error(), tc.wantInErr)
			}
		})
	}
}

// ── FetchCV: 不同方法发出不同的 query 形状 ───────────────────────────

func TestFetchCV_Success(t *testing.T) {
	const respJSON = `{
		"code": 0,
		"data": {
			"cv_list": [
				{"name": "声优甲", "role_name": "主角", "cv_type": 1},
				{"name": "声优乙", "role_name": "配角", "cv_type": 2}
			]
		}
	}`
	var gotReq *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReq = r
		_, _ = io.WriteString(w, respJSON)
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(srv.URL)
	cvs, err := c.FetchCV(context.Background(), "12345")
	if err != nil {
		t.Fatalf("FetchCV: %v", err)
	}
	if len(cvs) != 2 {
		t.Fatalf("len(cvs) = %d, want 2", len(cvs))
	}
	if !cvs[0].IsMain() || cvs[1].IsMain() {
		t.Errorf("IsMain wrong: %v, %v", cvs[0].IsMain(), cvs[1].IsMain())
	}
	// 关键断言: CV 接口 query 是 ?album_id=X&from=H5 (跟 Album 的 audio_id= 不同)
	if got, want := gotReq.URL.RawQuery, "album_id=12345&from=H5"; got != want {
		t.Errorf("query = %q, want %q", got, want)
	}
}

// ── FetchAudio: 服务端按 audio_id 过滤, audios_list 只回一条 ──────────

func TestFetchAudio_Success(t *testing.T) {
	// 服务端按 audio_id 过滤, 我们只关心 audios_list[0].
	const respJSON = `{
		"code": 0,
		"data": {
			"name": "观柳",
			"cover": "https://x.com/album_cover.png",
			"audios_list": [
				{"audio_id": 119222, "name": "原创配乐《问情》", "play": 4150, "cover": "https://x.com/audio_cover.png", "square": "https://x.com/audio_square.png"}
			]
		}
	}`
	var gotReq *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotReq = r
		_, _ = io.WriteString(w, respJSON)
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(srv.URL)
	audio, err := c.FetchAudio(context.Background(), "111621", "119222")
	if err != nil {
		t.Fatalf("FetchAudio: %v", err)
	}
	if audio.AudioID != 119222 || audio.Name != "原创配乐《问情》" {
		t.Errorf("audio = %#v", audio)
	}
	if audio.CoverSquare != "https://x.com/audio_square.png" {
		t.Errorf("CoverSquare = %q, want square URL", audio.CoverSquare)
	}
	if got, want := gotReq.URL.RawQuery, "album_id=111621&audio_id=119222"; got != want {
		t.Errorf("query = %q, want %q", got, want)
	}
}

// 服务端按 audio_id 找不到时, audios_list 为空 → 我们映射为 error 而不是 (nil, nil).
func TestFetchAudio_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"code":0,"data":{"audios_list":[]}}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(srv.URL)
	_, err := c.FetchAudio(context.Background(), "111621", "999999")
	if err == nil {
		t.Fatal("want not-found error, got nil")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %q, want substring 'not found'", err.Error())
	}
}

// ── ctx 真传到 HTTP 层: 慢 server + 紧 ctx → 应当返回 ctx err ─────────

func TestFetchAlbum_CtxCancel(t *testing.T) {
	// fake server 故意 sleep 200ms; ctx 50ms 超时.
	// 验证 client.fetch 用的是 http.NewRequestWithContext, ctx 真的传到了 HTTP 层——
	// 否则 ctx 超时但请求会傻等到 server 响应才返回.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		_, _ = io.WriteString(w, `{"code":0,"data":{}}`)
	}))
	t.Cleanup(srv.Close)

	c := newTestClient(srv.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := c.FetchAlbum(ctx, "12345")
	if err == nil {
		t.Fatal("want ctx deadline error, got nil")
	}
	if !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("err = %q, want substring 'context deadline exceeded'", err.Error())
	}
}
