package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notion"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notionfields"
)

// appVersion 是编译进二进制的版本号，构建期用 -ldflags 注入：
//
//	go build -ldflags "-X 'github.com/.../internal/api.appVersion=$(git describe --tags)'"
//
// 必须是 var 不能是 const：-X 只能改写包级 string 变量，对 const 静默无效。
// 不注入时（go run / go test）就是 "dev"。
var appVersion = "dev"

// webhookTimeout 是有出站调用的 webhook 的总时长上限 (见 DecoupleContext)。
const webhookTimeout = 2 * time.Minute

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

// Handler 返回组装好的 http.Handler（gin 路由 + 中间件）。
//
// 返回类型仍是 http.Handler 而不是 *gin.Engine: *gin.Engine 实现了 ServeHTTP,
// 所以 main.go 的 http.Server{Handler: ...} 和测试里的 h.ServeHTTP(rr, req) 一行都不用改——
// "框架只是 http.Handler 的一种实现", 这是 Go Web 生态能互通的根本原因.
//
// 用 gin.New() 而不是 gin.Default(): Default 会自动挂 gin.Logger() + gin.Recovery(),
// 但我们的日志统一走 slog, 所以自己挑中间件.
func (s *Server) Handler() http.Handler {
	r := gin.New()

	// ── Engine 配置 ──────────────────────────────────────────────────────────
	// 路径对但方法错时回 405 (gin 默认回 404). stdlib ServeMux 的 "POST /x" 模式天然回 405,
	// 打开它保持行为一致.
	r.HandleMethodNotAllowed = true
	// 让 *gin.Context 作为 context.Context 时把 Done/Err/Value 转发到 c.Request.Context().
	// 我们的代码一律显式传 c.Request.Context(), 这里打开只是兜底: 万一哪天手滑把 c 传给了下游,
	// 也不会丢掉 DecoupleContext 设的超时. (详见 learning.md "gin.Context 不是 r.Context()")
	r.ContextWithFallback = true
	// 不信任任何反向代理的 X-Forwarded-For——我们不用 c.ClientIP(), 关掉还能消除 debug 模式的警告.
	// 传 nil 不会返回 error (只有非法 CIDR 才会).
	_ = r.SetTrustedProxies(nil)

	// ── 全局中间件 ───────────────────────────────────────────────────────────
	// 顺序有讲究: LogRequests 在外层, Recover 在内层——panic 先被 Recover 转成 500,
	// 回到 LogRequests 时 c.Writer.Status() 已经是 500, 访问日志里能看到.
	r.Use(LogRequests(), Recover())

	// 404 / 405 也回统一 JSON 形状, 而不是 gin 默认的纯文本 "404 page not found".
	r.NoRoute(func(c *gin.Context) {
		abortWithError(c, http.StatusNotFound, "not found")
	})
	r.NoMethod(func(c *gin.Context) {
		abortWithError(c, http.StatusMethodNotAllowed, "method not allowed")
	})

	// ── 路由 ───────────────────────────────────────────────────────────────
	// 不鉴权的公开路由
	r.GET("/", s.handleIndex)
	r.GET("/health", s.handleHealth)

	requireKey := VerifyAPIKey(s.cfg.APIKey)

	// 单路由级中间件: 直接写在 handler 前面. webhook-debug 只 echo payload,
	// 没有出站调用, 只需要鉴权, 不需要 DecoupleContext.
	r.POST("/webhook-debug", requireKey, s.handleDebug)

	// 路由组: 组内所有路由共享 [鉴权, DecoupleContext] 两层中间件.
	// 对照 stdlib 版的 webhook := chain(VerifyAPIKey(...), DecoupleContext(...)).
	// 花括号只是视觉分组 (普通代码块), 不是语法要求——gin 社区的惯例写法.
	webhook := r.Group("/", requireKey, DecoupleContext(webhookTimeout))
	{
		webhook.POST("/webhook-album", s.handleAlbum)
		webhook.POST("/webhook-album-update", s.handleAlbumUpdate)
		webhook.POST("/webhook-audio", s.handleAudio)
		webhook.POST("/webhook-audio-update", s.handleAudioUpdate)
	}

	return r
}

// ── Handlers ────────────────────────────────────────────────────────────────
//
// gin handler 签名: func(c *gin.Context). c 同时扮演 stdlib 的 w (c.JSON / c.Writer)
// 和 r (c.Request / c.Query / c.GetHeader) 两个角色.
//
// 取 ctx 一律用 c.Request.Context()——它才是被 DecoupleContext 替换过的那条.

func (s *Server) handleIndex(c *gin.Context) {
	// gin.H 就是 map[string]any 的别名 (type H = map[string]any), 见 learning.md "gin.H 套路".
	c.JSON(http.StatusOK, gin.H{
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

func (s *Server) handleHealth(c *gin.Context) {
	// 结构稳定的响应仍然推荐用 struct——字段名由编译器把关, gin.H 适合临时/一次性的形状.
	c.JSON(http.StatusOK, healthResponse{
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
func (s *Server) handleAlbum(c *gin.Context) {
	ctx := c.Request.Context() // 已被 DecoupleContext 中间件替换为"无 cancel + 2 分钟超时"派生 ctx
	payload, ok := decodeWebhookPayload(c)
	if !ok {
		return
	}
	albumID, ok := extractAlbumID(c, payload)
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
		abortWithError(c, http.StatusBadGateway, "failed to fetch fanjiao data")
		return
	}

	// 2. 上传 cover（best-effort, 失败时 ID 留空, 该字段不会被写入 Notion）
	covers := s.uploadAlbumCovers(ctx, pkg.Album, nil)

	// 3. 映射 + 4. 写 Notion
	props := notion.BuildAlbumProperties(pkg, covers)
	if err := s.notion.UpdatePage(ctx, pageID, props, "🎧"); err != nil {
		slog.ErrorContext(ctx, "update notion", "err", err)
		abortWithError(c, http.StatusBadGateway, "failed to update notion page")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "album synced",
		"album":   pkg.Album.Name,
	})
}

// handleAlbumUpdate 处理 /webhook-album-update: 专辑部分字段同步。
// 与 /webhook-album 的唯一区别：只更新 payload 里 Update_selection 勾选的那些字段。
// 适用场景：专辑数据已经存在，只想刷新某几个字段（例如只刷新"播放"和"Tags"）。
func (s *Server) handleAlbumUpdate(c *gin.Context) {
	ctx := c.Request.Context() // DecoupleContext 中间件已替换
	payload, ok := decodeWebhookPayload(c)
	if !ok {
		return
	}
	albumID, ok := extractAlbumID(c, payload)
	if !ok {
		return
	}
	pageID := payload.Data.ID

	// 勾选为空 → 直接返回，不去拉 Fanjiao 也不写 Notion，省一次 API 调用
	selectedNames := payload.Data.Properties.UpdateSelection.Names()
	if len(selectedNames) == 0 {
		slog.InfoContext(ctx, "no update fields selected", "page_id", pageID, "album_id", albumID)
		c.JSON(http.StatusOK, gin.H{"status": "info", "message": "no update fields selected"})
		return
	}

	slog.InfoContext(ctx, "webhook-album-update accepted",
		"page_id", pageID, "album_id", albumID, "fields", selectedNames)

	// 拉 Fanjiao 数据（即使只更新一部分字段，还是要拉完整的，因为某些字段依赖其他字段的派生）
	pkg, err := s.fjService.FetchAlbumPackage(ctx, albumID)
	if err != nil {
		slog.ErrorContext(ctx, "fetch fanjiao", "err", err)
		abortWithError(c, http.StatusBadGateway, "failed to fetch fanjiao data")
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
		c.JSON(http.StatusOK, gin.H{"status": "warning", "message": "no matching fields in builder output"})
		return
	}

	if err := s.notion.UpdatePage(ctx, pageID, partial, "🎧"); err != nil {
		slog.ErrorContext(ctx, "update notion", "err", err)
		abortWithError(c, http.StatusBadGateway, "failed to update notion page")
		return
	}

	c.JSON(http.StatusOK, gin.H{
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
func (s *Server) handleDebug(c *gin.Context) {
	ctx := c.Request.Context()

	// 不 bind 到 DataSourceWebhook——debug 的意义就是看"所有字段"，
	// 用 any 接住整坨 JSON 保留原样。目标不是 struct 时 gin 不做 validator 校验, 只解码.
	var payload any
	if err := c.ShouldBindJSON(&payload); err != nil {
		slog.ErrorContext(ctx, "decode webhook body", "err", err)
		abortWithError(c, http.StatusBadRequest, "invalid JSON body")
		return
	}
	// 核心：把完整 payload 打进日志——按按钮的人看不到响应，但能通过日志看
	slog.InfoContext(ctx, "debug payload received", "payload", payload)

	c.JSON(http.StatusOK, gin.H{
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
func (s *Server) handleAudio(c *gin.Context) {
	ctx := c.Request.Context() // DecoupleContext 中间件已替换
	payload, ok := decodeWebhookPayload(c)
	if !ok {
		return
	}
	albumID, audioID, ok := extractAudioIDs(c, payload)
	if !ok {
		return
	}
	pageID := payload.Data.ID

	slog.InfoContext(ctx, "webhook-audio accepted",
		"page_id", pageID, "album_id", albumID, "audio_id", audioID)

	// 1. 拉 fanjiao
	pkg, err := s.fjService.FetchAudioPackage(ctx, albumID, audioID)
	if err != nil {
		slog.ErrorContext(ctx, "fetch fanjiao audio", "err", err)
		abortWithError(c, http.StatusBadGateway, "failed to fetch fanjiao audio data")
		return
	}

	// 2. 上传 cover (best-effort)
	coverID := s.uploadAudioCover(ctx, pkg.Audio, nil)

	// 3. 映射 + 4. 写 Notion
	props := notion.BuildAudioProperties(pkg, coverID)
	if err := s.notion.UpdatePage(ctx, pageID, props, "🎵"); err != nil {
		slog.ErrorContext(ctx, "update notion", "err", err)
		abortWithError(c, http.StatusBadGateway, "failed to update notion page")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "success",
		"message": "audio synced",
		"audio":   pkg.Audio.Name,
	})
}

// handleAudioUpdate 处理 /webhook-audio-update: 单集音频部分字段同步。
// 与 /webhook-audio 的唯一区别：只更新 payload 里 UpdateAudioSelection 勾选的那些字段。
// 适用场景：歌曲数据已经存在，只想刷新某几个字段（例如只刷新"播放"和"演唱"）。
func (s *Server) handleAudioUpdate(c *gin.Context) {
	ctx := c.Request.Context() // DecoupleContext 中间件已替换
	payload, ok := decodeWebhookPayload(c)
	if !ok {
		return
	}
	albumID, audioID, ok := extractAudioIDs(c, payload)
	if !ok {
		return
	}
	pageID := payload.Data.ID

	// 勾选为空 → 直接返回，不去拉 Fanjiao 也不写 Notion，省一次 API 调用
	selectedNames := payload.Data.Properties.UpdateAudioSelection.Names()
	if len(selectedNames) == 0 {
		slog.InfoContext(ctx, "no update fields selected",
			"page_id", pageID, "album_id", albumID, "audio_id", audioID)
		c.JSON(http.StatusOK, gin.H{"status": "info", "message": "no update fields selected"})
		return
	}

	slog.InfoContext(ctx, "webhook-audio-update accepted",
		"page_id", pageID, "album_id", albumID, "audio_id", audioID)

	// 1. 拉 Fanjiao 数据（即使只更新一部分字段，还是要拉完整的，因为某些字段依赖其他字段的派生）
	pkg, err := s.fjService.FetchAudioPackage(ctx, albumID, audioID)
	if err != nil {
		slog.ErrorContext(ctx, "fetch fanjiao audio", "err", err)
		abortWithError(c, http.StatusBadGateway, "failed to fetch fanjiao audio data")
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
		c.JSON(http.StatusOK, gin.H{"status": "warning", "message": "no matching fields in builder output"})
		return
	}

	// 3. 写 Notion
	if err := s.notion.UpdatePage(ctx, pageID, partial, "🎵"); err != nil {
		slog.ErrorContext(ctx, "update notion", "err", err)
		abortWithError(c, http.StatusBadGateway, "failed to update notion page")
		return
	}

	c.JSON(http.StatusOK, gin.H{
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

// abortWithError 是错误响应的单一出口: 统一 {"status":"error", "message": msg} 形状.
//
// 用 AbortWithStatusJSON 而不是 c.JSON: 在中间件里必须 Abort 才能阻止后续 handler 执行;
// 在业务 handler 里 Abort 虽然不是必须, 但统一用它, 语义更清楚 ("请求到此为止").
// 记住 Abort 不会 return——调用方紧接着要自己 return.
func abortWithError(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{
		"status":  "error",
		"message": msg,
	})
}

// decodeWebhookPayload 是所有 data-source webhook handler 的公共前置：
// 解 body + 校验 pageID 非空。失败时直接写 400，调用方拿到 ok=false 就 return。
//
// c.ShouldBindJSON 一次做两件事:
//  1. JSON 解码 (语法错 → *json.SyntaxError 等)
//  2. 按 struct 上的 `binding:"..."` tag 跑 go-playground/validator 校验
//     (DataSourcePayload.ID 带了 binding:"required", 空串 → validator.ValidationErrors)
//
// Should* 只返回 error, 响应由我们决定; Bind* (如 c.BindJSON) 会自动回 400 纯文本并 Abort,
// 响应形状不受控——所以 API 服务基本只用 Should*.
func decodeWebhookPayload(c *gin.Context) (DataSourceWebhook, bool) {
	var payload DataSourceWebhook
	if err := c.ShouldBindJSON(&payload); err != nil {
		slog.WarnContext(c.Request.Context(), "bind webhook body", "err", err)
		abortWithError(c, http.StatusBadRequest, bindErrorMessage(err))
		return payload, false
	}
	return payload, true
}

// bindErrorMessage 把 ShouldBindJSON 的 error 翻成给客户端看的文案.
//
// validator 的原始报错形如
// "Key: 'DataSourceWebhook.Data.ID' Error:Field validation for 'ID' failed on the 'required' tag",
// 太啰嗦也暴露内部 struct 名, 所以按字段路径映射成人话.
// errors.As 是从 error 链里"按类型捞出具体错误"的标准方式 (validator.ValidationErrors 是 slice 类型).
func bindErrorMessage(err error) string {
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return "invalid JSON body" // 不是校验错误 → 是 JSON 本身解析失败
	}
	for _, fe := range verrs {
		switch fe.StructNamespace() {
		case "DataSourceWebhook.Data.ID":
			return "missing page id in payload"
		}
	}
	return "invalid payload"
}

// extractAlbumID 从 payload 取 FanjiaoAlbumID 数字字段并转字符串。
// 未填时回 400——专辑类 handler 共用。
func extractAlbumID(c *gin.Context, payload DataSourceWebhook) (string, bool) {
	if payload.Data.Properties.FanjiaoAlbumID.Number == nil {
		abortWithError(c, http.StatusBadRequest, "missing FanjiaoAlbumID in properties")
		return "", false
	}
	return strconv.Itoa(*payload.Data.Properties.FanjiaoAlbumID.Number), true
}

// extractAudioIDs 从 payload 的 AudioURL 解出 album_id 和 audio_id。
// 任一缺失或 URL 格式错都回 400——音频类 handler 共用。
func extractAudioIDs(c *gin.Context, payload DataSourceWebhook) (albumID, audioID string, ok bool) {
	audioURL := payload.Data.Properties.AudioURL.URL
	if audioURL == "" {
		abortWithError(c, http.StatusBadRequest, "missing Audio_URL in properties")
		return "", "", false
	}
	u, err := url.Parse(audioURL)
	if err != nil {
		abortWithError(c, http.StatusBadRequest, "invalid Audio_URL format")
		return "", "", false
	}
	q := u.Query()
	albumID = q.Get("album_id")
	audioID = q.Get("audio_id")
	if albumID == "" || audioID == "" {
		abortWithError(c, http.StatusBadRequest, "Audio_URL missing album_id or audio_id query")
		return "", "", false
	}
	// 早校验数字: 用户填错 URL 是 400, 不是 502.
	// album_id 走 fanjiao 接口的 URL query, 非数字也能发出去但 Fanjiao 会回错,
	// handler 把它包成"failed to fetch fanjiao"→502, 把 client 错误怪到上游. 在入口拦掉.
	// audio_id 在 service 层会被 strconv.Atoi, 错误也会被同样误判. 一起在这拦.
	if _, err := strconv.Atoi(albumID); err != nil {
		abortWithError(c, http.StatusBadRequest, "Audio_URL album_id must be numeric")
		return "", "", false
	}
	if _, err := strconv.Atoi(audioID); err != nil {
		abortWithError(c, http.StatusBadRequest, "Audio_URL audio_id must be numeric")
		return "", "", false
	}
	return albumID, audioID, true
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
