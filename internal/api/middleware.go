package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

// gin 的中间件就是普通的 gin.HandlerFunc (func(*gin.Context))——和业务 handler 同一个类型。
// 它们被按注册顺序放进一条 HandlersChain 切片, 由 c.Next() 推进:
//
//	r.Use(A, B); r.POST("/x", C, h)  →  chain = [A, B, C, h]
//
//	A 前半段 → c.Next() → B 前半段 → c.Next() → C → h → C 返回 → B 后半段 → A 后半段
//
// 对照 stdlib 版: 那时是 func(http.Handler) http.Handler 一层套一层(洋葱是"嵌套出来的"),
// gin 是"一条切片 + 下标游标"(洋葱是"c.Next() 递归推进出来的"), 效果等价, 写法更平.
//
// 短路用 c.Abort*(): 它把游标拨到末尾, 后面的 handler 都不再执行.
// **注意**: Abort 不会 return——当前函数里 Abort 之后的代码照样跑, 所以 Abort 后要紧跟 return.

// VerifyAPIKey 返回一个中间件，校验请求的 YURI-API-KEY header 或 api_key query 参数。
// 若 expectedKey 为空（env 里没配 API_KEY），放行所有请求并打 warning——
// 和 Python 版行为一致，方便本地开发。
func VerifyAPIKey(expectedKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		if expectedKey == "" {
			slog.WarnContext(ctx, "API_KEY not configured, skipping validation")
			c.Next()
			return
		}

		provided := c.GetHeader("YURI-API-KEY")
		if provided == "" {
			provided = c.Query("api_key")
		}
		if provided != expectedKey {
			slog.WarnContext(ctx, "invalid API key",
				"path", c.Request.URL.Path, "provided_len", len(provided))
			abortWithError(c, http.StatusUnauthorized, "未授权访问")
			return
		}
		// 不写 c.Next() 也会继续往下走 (gin 在 handler 返回后自动推进游标);
		// 显式写出来只在"需要在下游执行完后再做事"时才必要——这里写出来是为了对称易读.
		c.Next()
	}
}

// LogRequests 是访问日志中间件——记录 method、path、route、status、耗时。
//
// 对比 stdlib 版: 那时要自己写 statusRecorder 包住 ResponseWriter 才能拿到状态码;
// gin 的 c.Writer 本身就是包装过的 gin.ResponseWriter, 直接 c.Writer.Status() 即可.
func LogRequests() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next() // ← 下游全部跑完才回到这里, 此时状态码已确定

		slog.InfoContext(c.Request.Context(), "request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"route", c.FullPath(), // 匹配到的路由模板; 404 时为空串
			"status", c.Writer.Status(),
			"latency", time.Since(start),
		)
	}
}

// Recover 把 handler 里的 panic 转成 JSON 500，并用 slog 记录堆栈。
//
// stdlib 的 http.Server 也会 recover panic, 但它只是打日志 + 直接断开连接, 客户端拿不到响应.
// gin.CustomRecoveryWithWriter 让我们自定义"recover 之后怎么回":
//   - 第一个参数 io.Discard: 关掉 gin 自带的彩色日志 (我们统一走 slog);
//   - handle 回调在 recover 的 defer 内执行, 此时 debug.Stack() 拿到的仍是 panic 现场的栈.
func Recover() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, rec any) {
		slog.ErrorContext(c.Request.Context(), "panic recovered",
			"panic", rec, "path", c.Request.URL.Path, "stack", string(debug.Stack()))
		abortWithError(c, http.StatusInternalServerError, "internal server error")
	})
}

// DecoupleContext 把请求 ctx 替换成"屏蔽 cancel + 自带超时"的派生 ctx,
// 后续 handler 通过 c.Request.Context() 拿到的就是这条新 ctx, 一路传给 fanjiao / Notion 等出站请求.
//
// 为什么需要: Notion 按钮 webhook 大约 10s 没响应就关连接, http.Server 随即 cancel
// 请求 ctx. 出站请求若直接复用入站 ctx, 会被一起 cancel 掉——日志报 "context canceled"
// 但 Notion 那边其实已经写成功了 (我们看到的是假阴性 error). WithoutCancel 保留 ctx 里的
// values (slog trace 等), 屏蔽 cancel 信号; WithTimeout 自带兜底, 防止悬挂.
//
// gin 里替换 ctx 的写法: 直接改 c.Request 字段 (*gin.Context 在整条链上是同一个对象,
// 下游自然看到新的 Request). stdlib 版是 next.ServeHTTP(w, r.WithContext(ctx)).
//
// 只挂在有出站调用的路由上 (webhook-album / -audio 等); 纯本地的 handler (例如
// webhook-debug 只 echo payload) 不需要, 避免给本可即时返回的请求套个 2 分钟超时.
func DecoupleContext(timeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), timeout)
		defer cancel() // c.Next() 返回 = 下游全部跑完, 这时再 cancel 才安全
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
