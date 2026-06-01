package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notion"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notionfields"
)

// appVersion 是编译进二进制的版本号。要换成 git tag 注入，用：
//
//	go build -ldflags "-X 'github.com/.../internal/api.appVersion=$(git describe --tags)'"
const appVersion = "0.1.0"

// Server 聚合 HTTP 层需要的依赖。依赖注入：由 main.go 传进来，
// 不在这里自己 new——方便测试时替换为 fake。
type Server struct {
	cfg        *config.Config
	fjService  *fanjiao.Service
	notion     *notion.Client
	coverCache *notion.CoverCache // 已上传 cover 的 url → file_upload_id 持久化缓存

	startTime time.Time // /health 计算 uptime 用
}

// NewServer 构造 Server。
func NewServer(cfg *config.Config, fjService *fanjiao.Service, notionClient *notion.Client, coverCache *notion.CoverCache) *Server {
	return &Server{
		cfg:        cfg,
		fjService:  fjService,
		notion:     notionClient,
		coverCache: coverCache,
		startTime:  time.Now(),
	}
}

// Handler 返回组装好的 http.Handler（带路由和中间件）。
// 返回 http.Handler 而不是具体 *http.ServeMux，调用方只关心接口。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// 不鉴权的公开路由
	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /health", s.handleHealth)

	// 鉴权 webhook——用 chain 把多个中间件叠起来
	authOnly := chain(VerifyAPIKey(s.cfg.APIKey))
	mux.Handle("POST /webhook-album",
		authOnly(http.HandlerFunc(s.handleAlbum)))
	mux.Handle("POST /webhook-album-update",
		authOnly(http.HandlerFunc(s.handleAlbumUpdate)))
	mux.Handle("POST /webhook-debug",
		authOnly(http.HandlerFunc(s.handleDebug)))
	mux.Handle("POST /webhook-audio",
		authOnly(http.HandlerFunc(s.handleAudio)))
	mux.Handle("POST /webhook-audio-update",
		authOnly(http.HandlerFunc(s.handleAudioUpdate)))
	// 最外层包一条访问日志中间件——所有路径都记
	return LogRequests()(mux)
}

// ── Handlers ────────────────────────────────────────────────────────────────

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"message": "YuriAudio2Notion-go webhook server is running",
	})
}

type healthResponse struct {
	Status        string `json:"status"`
	Version       string `json:"version"`
	Environment   string `json:"environment"`
	UptimeSeconds int64  `json:"uptime_seconds"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{
		Status:        "healthy",
		Version:       appVersion,
		Environment:   s.cfg.Env,
		UptimeSeconds: int64(time.Since(s.startTime).Seconds()),
	})
}

// handleAlbum 处理 /webhook-album: 专辑全量同步。
// 流程：
//  1. 解析 Notion payload 拿到 pageID + fanjiao album_id
//  2. 调用 fanjiao service 并发拉 Album + CV + 跑 description 解析
//  3. 映射成 Notion properties，PATCH 回 Notion 页面
func (s *Server) handleAlbum(w http.ResponseWriter, r *http.Request) {
	// 出站 ctx 与入站解耦: Notion 按钮 ~10s 就放弃, 不能让它关连接时把我们到 fanjiao /
	// Notion 的请求一起 cancel 掉. WithoutCancel 保留 ctx 里的 values (slog trace 等),
	// 屏蔽 cancel 信号; 再套自己的 2 分钟超时兜底.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()

	payload, ok := decodeWebhookPayload(w, r)
	if !ok {
		return
	}
	albumID, ok := extractAlbumID(w, payload)
	if !ok {
		return
	}
	pageID := payload.Data.ID

	slog.InfoContext(ctx, "webhook-album accepted",
		"page_id", pageID, "album_id", albumID)

	// 1. 拉 fanjiao
	pkg, err := s.fjService.FetchAlbumPackage(ctx, albumID)
	if err != nil {
		slog.ErrorContext(ctx, "fetch fanjiao", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"status": "error", "message": "failed to fetch fanjiao data",
		})
		return
	}

	// 2. 上传 cover（best-effort, 失败时 ID 留空, 该字段不会被写入 Notion）
	covers := s.uploadAlbumCovers(ctx, pkg.Album, nil)

	// 3. 映射 + 4. 写 Notion
	props := notion.BuildAlbumProperties(pkg, covers)
	if err := s.notion.UpdatePage(ctx, pageID, props, "🎧"); err != nil {
		slog.ErrorContext(ctx, "update notion", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"status": "error", "message": "failed to update notion page",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "success",
		"message": "album synced",
		"album":   pkg.Album.Name,
	})
}

// handleAlbumUpdate 处理 /webhook-album-update: 专辑部分字段同步。
// 与 /webhook-album 的唯一区别：只更新 payload 里 Update_selection 勾选的那些字段。
// 适用场景：专辑数据已经存在，只想刷新某几个字段（例如只刷新"播放"和"Tags"）。
func (s *Server) handleAlbumUpdate(w http.ResponseWriter, r *http.Request) {
	// 见 handleAlbum 注释——同样的入/出站 ctx 解耦.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()

	payload, ok := decodeWebhookPayload(w, r)
	if !ok {
		return
	}
	albumID, ok := extractAlbumID(w, payload)
	if !ok {
		return
	}
	pageID := payload.Data.ID

	// 勾选为空 → 直接返回，不去拉 Fanjiao 也不写 Notion，省一次 API 调用
	selectedNames := payload.Data.Properties.UpdateSelection.Names()
	if len(selectedNames) == 0 {
		slog.InfoContext(ctx, "no update fields selected", "page_id", pageID, "album_id", albumID)
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "info", "message": "no update fields selected",
		})
		return
	}

	slog.InfoContext(ctx, "webhook-album-update accepted",
		"page_id", pageID, "album_id", albumID, "fields", selectedNames)

	// 拉 Fanjiao 数据（即使只更新一部分字段，还是要拉完整的，因为某些字段依赖其他字段的派生）
	pkg, err := s.fjService.FetchAlbumPackage(ctx, albumID)
	if err != nil {
		slog.ErrorContext(ctx, "fetch fanjiao", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"status": "error", "message": "failed to fetch fanjiao data",
		})
		return
	}

	// 只上传勾选了的 cover 字段——避免给 partial 更新浪费 3 次上传带宽
	wanted := makeStringSet(selectedNames)
	covers := s.uploadAlbumCovers(ctx, pkg.Album, wanted)

	// 先 build 全量，再 Subset 挑出勾选的那些——和 Python 版的 build_partial_properties 行为等价。
	all := notion.BuildAlbumProperties(pkg, covers)
	partial := notion.Subset(all, selectedNames)

	// 勾选了但我们 builder 没覆盖的字段 → partial 会比 selectedNames 短
	if len(partial) < len(selectedNames) {
		skipped := findMissing(selectedNames, partial)
		slog.WarnContext(ctx, "some selected fields not in builder output", "skipped", skipped)
	}

	if len(partial) == 0 {
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "warning", "message": "no matching fields in builder output",
		})
		return
	}

	if err := s.notion.UpdatePage(ctx, pageID, partial, "🎧"); err != nil {
		slog.ErrorContext(ctx, "update notion", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"status": "error", "message": "failed to update notion page",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "success",
		"message": "album partially synced",
		"album":   pkg.Album.Name,
		"updated": selectedNames,
	})
}

// handleDebug 处理 /webhook-debug: 调试端点。
// 把 Notion 发来的 payload **原样打进服务日志 + echo 回去**——
// 不做任何业务处理，专门用来摸清 Notion webhook 的真实字段形状
// （比如调查某个新属性 Notion 发过来长什么样）。
func (s *Server) handleDebug(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// 不 decode 到 DataSourceWebhook——debug 的意义就是看"所有字段"，
	// 用 any 接住整坨 JSON 保留原样。
	var payload any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		slog.ErrorContext(ctx, "decode webhook body", "err", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"status": "error", "message": "invalid JSON body",
		})
		return
	}
	// 核心：把完整 payload 打进日志——按按钮的人看不到响应，但能通过日志看
	slog.InfoContext(ctx, "debug payload received", "payload", payload)

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "success",
		"message": "debug payload received",
		"payload": payload,
	})

}

// handleAudio 处理 /webhook-audio: 单集音频全量同步。
// 流程：
//  1. 解析 Notion payload 拿到 pageID + fanjiao album_id
//  2. 调用 fanjiao service 并发拉 Audio
//  3. 映射成 Notion properties，PATCH 回 Notion 页面
func (s *Server) handleAudio(w http.ResponseWriter, r *http.Request) {
	// 见 handleAlbum 注释——同样的入/出站 ctx 解耦.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()

	payload, ok := decodeWebhookPayload(w, r)
	if !ok {
		return
	}
	albumID, audioID, ok := extractAudioIDs(w, payload)
	if !ok {
		return
	}
	pageID := payload.Data.ID

	slog.InfoContext(ctx, "webhook-audio accepted",
		"page_id", pageID, "album_id", albumID, "audio_id", audioID)

	// 1. 拉饭角
	pkg, err := s.fjService.FetchAudioPackage(ctx, albumID, audioID)
	if err != nil {
		slog.ErrorContext(ctx, "fetch fanjiao audio", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"status": "error", "message": "failed to fetch fanjiao audio data",
		})
		return
	}

	// 2. 上传 cover (best-effort)
	coverID := s.uploadAudioCover(ctx, pkg.Audio, nil)

	// 3. 映射 + 4. 写 Notion
	props := notion.BuildAudioProperties(pkg, coverID)
	if err := s.notion.UpdatePage(ctx, pageID, props, "🎵"); err != nil {
		slog.ErrorContext(ctx, "update notion", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"status": "error", "message": "failed to update notion page",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "success",
		"message": "audio synced",
		"audio":   pkg.Audio.Name,
	})
}

// handleAudioUpdate 处理 /webhook-audio-update: 单集音频部分字段同步。
// 与 /webhook-audio 的唯一区别：只更新 payload 里 UpdateAudioSelection 勾选的那些字段。
// 适用场景：歌曲数据已经存在，只想刷新某几个字段（例如只刷新"播放"和"演唱"）。
func (s *Server) handleAudioUpdate(w http.ResponseWriter, r *http.Request) {
	// 见 handleAlbum 注释——同样的入/出站 ctx 解耦.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()

	payload, ok := decodeWebhookPayload(w, r)
	if !ok {
		return
	}
	albumID, audioID, ok := extractAudioIDs(w, payload)
	if !ok {
		return
	}
	pageID := payload.Data.ID

	// 勾选为空 → 直接返回，不去拉 Fanjiao 也不写 Notion，省一次 API 调用
	selectedNames := payload.Data.Properties.UpdateAudioSelection.Names()
	if len(selectedNames) == 0 {
		slog.InfoContext(ctx, "no update fields selected",
			"page_id", pageID, "album_id", albumID, "audio_id", audioID)
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "info", "message": "no update fields selected",
		})
		return
	}

	slog.InfoContext(ctx, "webhook-audio-update accepted",
		"page_id", pageID, "album_id", albumID, "audio_id", audioID)

	// 1. 拉 Fanjiao 数据（即使只更新一部分字段，还是要拉完整的，因为某些字段依赖其他字段的派生）
	pkg, err := s.fjService.FetchAudioPackage(ctx, albumID, audioID)
	if err != nil {
		slog.ErrorContext(ctx, "fetch fanjiao audio", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"status": "error", "message": "failed to fetch fanjiao audio data",
		})
		return
	}

	// 2. 只在勾选了 cover 时才上传——audio 只有一个 cover 字段
	wanted := makeStringSet(selectedNames)
	coverID := s.uploadAudioCover(ctx, pkg.Audio, wanted)

	// 先 build 全量，再 Subset 挑出勾选的那些——和 Python 版的 build_partial_properties 行为等价。
	all := notion.BuildAudioProperties(pkg, coverID)
	partial := notion.Subset(all, selectedNames)

	// 勾选了但我们 builder 没覆盖的字段 → partial 会比 selectedNames 短
	if len(partial) < len(selectedNames) {
		skipped := findMissing(selectedNames, partial)
		slog.WarnContext(ctx, "some selected fields not in builder output", "skipped", skipped)
	}

	if len(partial) == 0 {
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "warning", "message": "no matching fields in builder output",
		})
		return
	}

	// 3. 写 Notion
	if err := s.notion.UpdatePage(ctx, pageID, partial, "🎵"); err != nil {
		slog.ErrorContext(ctx, "update notion", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"status": "error", "message": "failed to update notion page",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "success",
		"message": "audio partially synced",
		"audio":   pkg.Audio.Name,
		"updated": selectedNames,
	})
}

// findMissing 返回 names 中不在 got 里的 key——只用于日志提示。
func findMissing(names []string, got notion.Properties) []string {
	var missing []string
	for _, n := range names {
		if _, ok := got[n]; !ok {
			missing = append(missing, n)
		}
	}
	return missing
}

// ── Helpers ────────────────────────────────────────────────────────────────

// writeJSON 是所有 JSON 响应的单一出口——设 Content-Type、写状态码、流式编码。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// decodeWebhookPayload 是所有 data-source webhook handler 的公共前置：
// 解 body + 校验 pageID 非空。失败时直接写 400，调用方拿到 ok=false 就 return。
func decodeWebhookPayload(w http.ResponseWriter, r *http.Request) (DataSourceWebhook, bool) {
	var payload DataSourceWebhook
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		slog.ErrorContext(r.Context(), "decode webhook body", "err", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"status": "error", "message": "invalid JSON body",
		})
		return payload, false
	}
	if payload.Data.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"status": "error", "message": "missing page id in payload",
		})
		return payload, false
	}
	return payload, true
}

// extractAlbumID 从 payload 取 FanjiaoAlbumID 数字字段并转字符串。
// 未填时回 400——专辑类 handler 共用。
func extractAlbumID(w http.ResponseWriter, payload DataSourceWebhook) (string, bool) {
	if payload.Data.Properties.FanjiaoAlbumID.Number == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"status": "error", "message": "missing FanjiaoAlbumID in properties",
		})
		return "", false
	}
	return strconv.Itoa(*payload.Data.Properties.FanjiaoAlbumID.Number), true
}

// uploadAlbumCovers 并发上传 album 三个 cover 变体到 Notion, 返回 file_upload_id 集合.
//
// **best-effort**: 任一上传失败只 warn log, 对应 ID 留空 → BuildAlbumProperties
// 看到空 ID 不写该字段 → Notion 已有的 cover 不被覆盖. cover 是非关键字段, 不应阻塞
// name/play/tags 等核心字段的更新.
//
// wantedFields 不为 nil 时, 只上传字段名在 set 中的那些 cover (用于 partial-update,
// 避免给没勾选的 cover 也浪费一次上传). 为 nil = 上传全部.
//
// 并发安全: 三个 goroutine 各写 ids 的不同字段, 彼此无竞争; wg.Wait() happens-after
// 所有 goroutine 的 wg.Done(), 保证返回时所有写入对调用方可见.
func (s *Server) uploadAlbumCovers(ctx context.Context, album *fanjiao.Album, wantedFields map[string]bool) notion.AlbumCoverIDs {
	var (
		ids notion.AlbumCoverIDs
		wg  sync.WaitGroup
	)
	// 三个 cover 共享 album 名前缀, 但后缀不同——base name 由 (album.Name + suffix) 拼成,
	// 真正的扩展 ".png"/".jpg" 由 UploadFileFromURL 内部探测后追加.
	//
	// coverCache.Upload 内部: 先查缓存 + 校验 → 命中就 ~500ms 返回; 否则真上传.
	upload := func(srcURL, fieldName, suffix string, dst *string) {
		defer wg.Done()
		if srcURL == "" {
			return
		}
		if wantedFields != nil && !wantedFields[fieldName] {
			return
		}
		baseName := album.Name + suffix
		id, err := s.coverCache.Upload(ctx, srcURL, baseName)
		if err != nil {
			slog.WarnContext(ctx, "upload album cover failed",
				"field", fieldName, "src", srcURL, "err", err)
			return
		}
		*dst = id
	}
	wg.Add(3)
	go upload(album.Cover, string(notionfields.AlbumCover), "_cover", &ids.Cover)
	go upload(album.Horizontal, string(notionfields.AlbumCoverHorizontal), "_horizontal", &ids.Horizontal)
	go upload(album.Square, string(notionfields.AlbumCoverSquare), "_square", &ids.Square)
	wg.Wait()
	return ids
}

// uploadAudioCover 上传单集音频的 cover 到 Notion.
// 同样 best-effort, 失败返回 "" → BuildAudioProperties 不写该字段.
//
// 源 URL 优先级: CoverSquare (方版, Notion 卡片显示更协调) > Cover (竖版回退).
// 两者都空 → 返回 "" 跳过上传.
func (s *Server) uploadAudioCover(ctx context.Context, audio *fanjiao.Audio, wantedFields map[string]bool) string {
	srcURL := audio.CoverSquare
	if srcURL == "" {
		srcURL = audio.Cover
	}
	if srcURL == "" {
		return ""
	}
	if wantedFields != nil && !wantedFields[string(notionfields.AudioCover)] {
		return ""
	}
	id, err := s.coverCache.Upload(ctx, srcURL, audio.Name+"_cover")
	if err != nil {
		slog.WarnContext(ctx, "upload audio cover failed", "src", srcURL, "err", err)
		return ""
	}
	return id
}

// makeStringSet 把 []string 翻成 map[string]bool, 方便 O(1) 查 "在不在".
func makeStringSet(xs []string) map[string]bool {
	set := make(map[string]bool, len(xs))
	for _, x := range xs {
		set[x] = true
	}
	return set
}

// extractAudioIDs 从 payload 的 AudioURL 解出 album_id 和 audio_id。
// 任一缺失或 URL 格式错都回 400——音频类 handler 共用。
func extractAudioIDs(w http.ResponseWriter, payload DataSourceWebhook) (albumID, audioID string, ok bool) {
	audioURL := payload.Data.Properties.AudioURL.URL
	if audioURL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"status": "error", "message": "missing Audio_URL in properties",
		})
		return "", "", false
	}
	u, err := url.Parse(audioURL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"status": "error", "message": "invalid Audio_URL format",
		})
		return "", "", false
	}
	q := u.Query()
	albumID = q.Get("album_id")
	audioID = q.Get("audio_id")
	if albumID == "" || audioID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"status": "error", "message": "Audio_URL missing album_id or audio_id query",
		})
		return "", "", false
	}
	return albumID, audioID, true
}
