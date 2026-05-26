package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notion"
)

const testAPIKey = "test-key-42"

// ── Fake servers ────────────────────────────────────────────────────────────

func fakeFanjiaoServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()

	mux.HandleFunc("/album", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":0,"message":"ok","data":{
			"name":"测试专辑","author_name":"作者A","up_name":"主播A",
			"description":"简介\n---\n附加","cover":"","horizontal":"","square":"",
			"play":1000,"liked":200,"ori_price":0,
			"publish_date":"2026-01-01T00:00:00Z","update_frequency":"",
			"tags":{"content_tag":[],"style_tag":[]}
		}}`)
	})

	mux.HandleFunc("/cv", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":0,"message":"ok","data":{
			"cv_list":[{"name":"CV张三","role_name":"男主","cv_type":1}],"total":1
		}}`)
	})

	mux.HandleFunc("/audio", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":0,"message":"ok","data":{
			"audios_list":[{
				"audio_id":777,"name":"第一集","description":"",
				"cover":"","square":"",
				"publish_date":"2026-01-01T00:00:00Z","play":500,"subtitle":""
			}]
		}}`)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func fakeNotionServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// newTestHandler 构建完整 handler 链：fake fanjiao + fake notion + middleware + 路由。
// 返回值可以直接 ServeHTTP 到 httptest.NewRecorder 上。
func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	fjSrv := fakeFanjiaoServer(t)
	notionSrv := fakeNotionServer(t)

	cfg := &config.Config{
		Env:                 "test",
		APIKey:              testAPIKey,
		FanjiaoSalt:         "test-salt",
		FanjiaoBaseURL:      fjSrv.URL + "/album",
		FanjiaoCVBaseURL:    fjSrv.URL + "/cv",
		FanjiaoAudioBaseURL: fjSrv.URL + "/audio",
		NotionToken:         "test-token",
		NotionDataSourceID:  "test-ds-id",
	}

	fjClient := fanjiao.New(cfg)
	notionClient := notion.New(cfg)
	notionClient.SetBaseURL(notionSrv.URL)

	cachePath := t.TempDir() + "/cache.json"
	coverCache, err := notion.NewCoverCache(notionClient, cachePath)
	if err != nil {
		t.Fatalf("create cover cache: %v", err)
	}

	return NewServer(cfg, fanjiao.NewService(fjClient), notionClient, coverCache).Handler()
}

// decodeBody 解码 response recorder 的 JSON body。
func decodeBody(t *testing.T, rr *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&m); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	return m
}

// ── VerifyAPIKey middleware ─────────────────────────────────────────────────

func TestVerifyAPIKey(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	tests := []struct {
		name        string
		expectedKey string
		header      string
		query       string
		wantStatus  int
		wantBody    string
	}{
		{"valid header", "secret", "secret", "", http.StatusOK, "ok"},
		{"valid query param", "secret", "", "secret", http.StatusOK, "ok"},
		{"invalid header", "secret", "wrong", "", http.StatusUnauthorized, "未授权访问"},
		{"missing key", "secret", "", "", http.StatusUnauthorized, "未授权访问"},
		{"no key configured", "", "", "", http.StatusOK, "ok"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mw := VerifyAPIKey(tt.expectedKey)
			h := mw(okHandler)

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			if tt.header != "" {
				req.Header.Set("YURI-API-KEY", tt.header)
			}
			if tt.query != "" {
				req.URL.RawQuery = "api_key=" + tt.query
			}

			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rr.Code, tt.wantStatus)
			}
			if !strings.Contains(rr.Body.String(), tt.wantBody) {
				t.Errorf("body = %q, want substring %q", rr.Body.String(), tt.wantBody)
			}
		})
	}
}

// ── Public routes (no auth) ────────────────────────────────────────────────

func TestHandleIndex(t *testing.T) {
	h := newTestHandler(t)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := decodeBody(t, rr)
	if body["status"] != "ok" {
		t.Errorf("status field = %v, want ok", body["status"])
	}
}

func TestHandleHealth(t *testing.T) {
	h := newTestHandler(t)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := decodeBody(t, rr)
	if body["version"] != appVersion {
		t.Errorf("version = %v, want %s", body["version"], appVersion)
	}
	if body["environment"] != "test" {
		t.Errorf("environment = %v, want test", body["environment"])
	}
}

// ── /webhook-album ─────────────────────────────────────────────────────────

func TestHandleAlbum_Success(t *testing.T) {
	h := newTestHandler(t)

	payload := `{"data":{"id":"page-abc","properties":{"FanjiaoAlbumID":{"number":42}}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook-album", strings.NewReader(payload))
	req.Header.Set("YURI-API-KEY", testAPIKey)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rr.Code, rr.Body.String())
	}
	body := decodeBody(t, rr)
	if body["status"] != "success" {
		t.Errorf("status = %v, want success", body["status"])
	}
	if body["album"] != "测试专辑" {
		t.Errorf("album = %v, want 测试专辑", body["album"])
	}
}

func TestHandleAlbum_Errors(t *testing.T) {
	h := newTestHandler(t)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantMsg    string
	}{
		{
			"invalid JSON",
			`not json at all`,
			http.StatusBadRequest, "invalid JSON body",
		},
		{
			"missing page id",
			`{"data":{"id":"","properties":{"FanjiaoAlbumID":{"number":42}}}}`,
			http.StatusBadRequest, "missing page id",
		},
		{
			"missing album id",
			`{"data":{"id":"page-1","properties":{}}}`,
			http.StatusBadRequest, "missing FanjiaoAlbumID",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/webhook-album", strings.NewReader(tt.body))
			req.Header.Set("YURI-API-KEY", testAPIKey)

			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rr.Code, tt.wantStatus)
			}
			if !strings.Contains(rr.Body.String(), tt.wantMsg) {
				t.Errorf("body = %q, want substring %q", rr.Body.String(), tt.wantMsg)
			}
		})
	}
}

func TestHandleAlbum_Unauthorized(t *testing.T) {
	h := newTestHandler(t)

	payload := `{"data":{"id":"page-abc","properties":{"FanjiaoAlbumID":{"number":42}}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook-album", strings.NewReader(payload))
	// no API key header

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rr.Code)
	}
}

// ── /webhook-album-update ──────────────────────────────────────────────────

func TestHandleAlbumUpdate_Success(t *testing.T) {
	h := newTestHandler(t)

	payload := `{"data":{"id":"page-abc","properties":{
		"FanjiaoAlbumID":{"number":42},
		"Update_selection":{"multi_select":[{"name":"Name"},{"name":"播放"}]}
	}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook-album-update", strings.NewReader(payload))
	req.Header.Set("YURI-API-KEY", testAPIKey)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rr.Code, rr.Body.String())
	}
	body := decodeBody(t, rr)
	if body["status"] != "success" {
		t.Errorf("status = %v, want success", body["status"])
	}
	if body["album"] != "测试专辑" {
		t.Errorf("album = %v, want 测试专辑", body["album"])
	}
}

func TestHandleAlbumUpdate_EmptySelection(t *testing.T) {
	h := newTestHandler(t)

	payload := `{"data":{"id":"page-abc","properties":{
		"FanjiaoAlbumID":{"number":42},
		"Update_selection":{"multi_select":[]}
	}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook-album-update", strings.NewReader(payload))
	req.Header.Set("YURI-API-KEY", testAPIKey)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := decodeBody(t, rr)
	if body["status"] != "info" {
		t.Errorf("status = %v, want info", body["status"])
	}
	if msg, _ := body["message"].(string); msg != "no update fields selected" {
		t.Errorf("message = %q, want %q", msg, "no update fields selected")
	}
}

// ── /webhook-debug ─────────────────────────────────────────────────────────

func TestHandleDebug(t *testing.T) {
	h := newTestHandler(t)

	payload := `{"foo":"bar","nested":{"x":1}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook-debug", strings.NewReader(payload))
	req.Header.Set("YURI-API-KEY", testAPIKey)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := decodeBody(t, rr)
	if body["status"] != "success" {
		t.Errorf("status = %v, want success", body["status"])
	}
	// payload field should echo what we sent
	echoed, ok := body["payload"].(map[string]any)
	if !ok {
		t.Fatalf("payload field not a map: %T", body["payload"])
	}
	if echoed["foo"] != "bar" {
		t.Errorf("echoed payload foo = %v, want bar", echoed["foo"])
	}
}

// ── /webhook-audio ─────────────────────────────────────────────────────────

func TestHandleAudio_Success(t *testing.T) {
	h := newTestHandler(t)

	payload := `{"data":{"id":"page-xyz","properties":{
		"Audio_URL":{"url":"https://example.com/play?album_id=42&audio_id=777"}
	}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook-audio", strings.NewReader(payload))
	req.Header.Set("YURI-API-KEY", testAPIKey)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rr.Code, rr.Body.String())
	}
	body := decodeBody(t, rr)
	if body["status"] != "success" {
		t.Errorf("status = %v, want success", body["status"])
	}
	if body["audio"] != "第一集" {
		t.Errorf("audio = %v, want 第一集", body["audio"])
	}
}

func TestHandleAudio_Errors(t *testing.T) {
	h := newTestHandler(t)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantMsg    string
	}{
		{
			"missing Audio_URL",
			`{"data":{"id":"page-1","properties":{}}}`,
			http.StatusBadRequest, "missing Audio_URL",
		},
		{
			"missing query params",
			`{"data":{"id":"page-1","properties":{"Audio_URL":{"url":"https://example.com/play"}}}}`,
			http.StatusBadRequest, "missing album_id or audio_id",
		},
		{
			"missing audio_id only",
			`{"data":{"id":"page-1","properties":{"Audio_URL":{"url":"https://example.com/play?album_id=42"}}}}`,
			http.StatusBadRequest, "missing album_id or audio_id",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/webhook-audio", strings.NewReader(tt.body))
			req.Header.Set("YURI-API-KEY", testAPIKey)

			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rr.Code, tt.wantStatus)
			}
			if !strings.Contains(rr.Body.String(), tt.wantMsg) {
				t.Errorf("body = %q, want substring %q", rr.Body.String(), tt.wantMsg)
			}
		})
	}
}

// ── /webhook-audio-update ──────────────────────────────────────────────────

func TestHandleAudioUpdate_Success(t *testing.T) {
	h := newTestHandler(t)

	payload := `{"data":{"id":"page-xyz","properties":{
		"Audio_URL":{"url":"https://example.com/play?album_id=42&audio_id=777"},
		"UpdateAudioSelection":{"multi_select":[{"name":"Name"},{"name":"播放"}]}
	}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook-audio-update", strings.NewReader(payload))
	req.Header.Set("YURI-API-KEY", testAPIKey)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rr.Code, rr.Body.String())
	}
	body := decodeBody(t, rr)
	if body["status"] != "success" {
		t.Errorf("status = %v, want success", body["status"])
	}
	if body["audio"] != "第一集" {
		t.Errorf("audio = %v, want 第一集", body["audio"])
	}
}

func TestHandleAudioUpdate_EmptySelection(t *testing.T) {
	h := newTestHandler(t)

	payload := `{"data":{"id":"page-xyz","properties":{
		"Audio_URL":{"url":"https://example.com/play?album_id=42&audio_id=777"},
		"UpdateAudioSelection":{"multi_select":[]}
	}}}`
	req := httptest.NewRequest(http.MethodPost, "/webhook-audio-update", strings.NewReader(payload))
	req.Header.Set("YURI-API-KEY", testAPIKey)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := decodeBody(t, rr)
	if body["status"] != "info" {
		t.Errorf("status = %v, want info", body["status"])
	}
}
