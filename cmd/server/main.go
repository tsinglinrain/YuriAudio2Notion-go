// Package main 是 webhook 服务的入口。
// 组装依赖 → 起 http server → 监听 Ctrl+C 优雅退出。
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tsinglinrain/yuriaudio2notion-go/internal/api"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/config"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/fanjiao"
	"github.com/tsinglinrain/yuriaudio2notion-go/internal/notion"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// 结构化日志。开发模式输出 text，生产输出 JSON——运维更好处理。
	var handler slog.Handler
	if cfg.IsDev() {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
	} else {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	}
	slog.SetDefault(slog.New(handler))

	// gin 有三种模式: debug (默认, 启动时打印路由表和各种 [GIN-debug] 警告) / release / test.
	// 模式是**包级全局变量**, 必须在 gin.New() 之前设——所以放在 main 里, 而不是藏进 api 包.
	// 生产环境切 release, 开发保留 debug, 能直接看到注册了哪些路由.
	if !cfg.IsDev() {
		gin.SetMode(gin.ReleaseMode)
	}

	// 组装依赖链：config → clients → service → api server
	fjClient := fanjiao.New(cfg)
	fjService := fanjiao.NewService(fjClient)
	notionClient := notion.New(cfg)

	// cover 上传缓存——避免每次 sync 重复传同一图片产生 Notion 孤儿 file_upload_id.
	// 文件路径相对于 server 工作目录: 部署到 Docker 时挂载 volume 到这个文件即可持久化.
	coverCache, err := notion.NewCoverCache(notionClient, "cover_cache.json")
	if err != nil {
		log.Fatalf("load cover cache: %v", err)
	}
	slog.Info("cover cache loaded", "entries", coverCache.Len())

	server := api.NewServer(cfg, fjService, notionClient, coverCache)

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      server.Handler(),
		ReadTimeout:  15 * time.Second, // 包括读 body（Notion payload 可能不小）
		WriteTimeout: 2 * time.Minute,  // handler 要调 Fanjiao + Notion，给足时间
		IdleTimeout:  60 * time.Second,
	}

	// ── 优雅退出 ─────────────────────────────────────────────────────
	// 在 goroutine 里起服务，主 goroutine 等信号；收到 Ctrl+C / SIGTERM 时
	// 调 srv.Shutdown(ctx) 让正在处理的请求跑完再关 listener。
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	// signal.Notify 把 OS 信号转成 channel message
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		log.Fatalf("server error: %v", err)
	case sig := <-stop:
		slog.Info("shutdown signal received", "signal", sig.String())
	}

	// 10 秒超时：正在处理的请求还能跑完，超过就强制退
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("graceful shutdown failed: %v", err)
	}
	slog.Info("server stopped")
}
