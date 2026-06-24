package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// Middleware 是"接受下一层 handler、返回包了一层的新 handler"的标准形状。
// Go 没有 Python 的 @decorator 语法糖，但这个类型完全等价——把每层职责串成链：
//
//	mux.Handle("/x", VerifyAPIKey(key)(someHandler))
//	                 └── Middleware ─┘ └── http.Handler ─┘
type Middleware func(http.Handler) http.Handler

// VerifyAPIKey 返回一个中间件，校验请求的 YURI-API-KEY header 或 api_key query 参数。
// 若 expectedKey 为空（env 里没配 API_KEY），放行所有请求并打 warning——
// 和 Python 版行为一致，方便本地开发。
func VerifyAPIKey(expectedKey string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if expectedKey == "" {
				slog.WarnContext(r.Context(), "API_KEY not configured, skipping validation")
				next.ServeHTTP(w, r)
				return
			}

			provided := r.Header.Get("YURI-API-KEY")
			if provided == "" {
				provided = r.URL.Query().Get("api_key")
			}
			if provided != expectedKey {
				slog.WarnContext(r.Context(), "invalid API key",
					"path", r.URL.Path, "provided_len", len(provided))
				writeError(w, http.StatusUnauthorized, "未授权访问")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// LogRequests 是一条轻量访问日志中间件——记录 method、path、status、耗时。
// 生产环境通常还会加 request_id / panic recovery 等，这里简化。
func LogRequests() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 包一层 ResponseWriter 以捕获 status code。
			rw := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rw, r)
			slog.InfoContext(r.Context(), "request",
				"method", r.Method, "path", r.URL.Path, "status", rw.status)
		})
	}
}

// statusRecorder 是 ResponseWriter 的装饰器：记录调用方 WriteHeader 传了什么状态码。
// handler 没显式调 WriteHeader 时默认 200——所以 status 初始化为 200。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// DecoupleContext 把入站 r.Context() 替换成"屏蔽 cancel + 自带超时"的派生 ctx,
// 后续 handler 通过 r.Context() 拿到的就是这条新 ctx, 一路传给 fanjiao / Notion 等出站请求.
//
// 为什么需要: Notion 按钮 webhook 大约 10s 没响应就关连接, http.Server 随即 cancel
// r.Context(). 出站请求若直接复用入站 ctx, 会被一起 cancel 掉——日志报 "context canceled"
// 但 Notion 那边其实已经写成功了 (我们看到的是假阴性 error). WithoutCancel 保留 ctx 里的
// values (slog trace 等), 屏蔽 cancel 信号; WithTimeout 自带兜底, 防止悬挂.
//
// 只挂在有出站调用的路由上 (webhook-album / -audio 等); 纯本地的 handler (例如
// webhook-debug 只 echo payload) 不需要, 避免给本可即时返回的请求套个 2 分钟超时.
func DecoupleContext(timeout time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), timeout)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// chain 按从左到右的顺序组合多个中间件：chain(A, B, C)(h) == A(B(C(h)))。
// 请求进入时先走 A，最内层才是 h；响应返回时反向。
func chain(mws ...Middleware) Middleware {
	return func(final http.Handler) http.Handler {
		for i := len(mws) - 1; i >= 0; i-- {
			final = mws[i](final)
		}
		return final
	}
}
