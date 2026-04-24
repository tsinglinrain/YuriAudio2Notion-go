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

	// 组装依赖链：config → clients → service → api server
	fjClient := fanjiao.New(cfg)
	fjService := fanjiao.NewService(fjClient)
	notionClient := notion.New(cfg)
	server := api.NewServer(cfg, fjService, notionClient)

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      server.Handler(),
		ReadTimeout:  15 * time.Second, // 包括读 body（Notion payload 可能不小）
		WriteTimeout: 60 * time.Second, // handler 要调 Fanjiao + Notion，给足时间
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
