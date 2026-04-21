// Package config 负责加载并校验运行所需的环境变量。
//
// 启动期一次性加载（fail-fast）：缺少任何必需变量直接返回 error，
// 由调用方决定是否 log.Fatal。这样避免运行中才发现配置缺失。
package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config 持有所有运行期配置。
// 字段大写导出，外部包可直接读取（这是不可变的运行时常量，无需 getter）。
type Config struct {
	// 应用
	Env  string // development | production
	Host string
	Port int

	// Fanjiao API
	FanjiaoSalt         string
	FanjiaoBaseURL      string
	FanjiaoCVBaseURL    string
	FanjiaoAudioBaseURL string

	// Notion
	NotionToken        string
	NotionDataSourceID string

	// Webhook 鉴权（可选；未设置则放行所有请求并打印 warning）
	APIKey string
}

// Load 从环境变量（含 .env 文件）构造 Config。
// .env 文件不存在不算错——生产环境通常通过真正的环境变量注入。
func Load() (*Config, error) {
	_ = godotenv.Load() // 忽略"文件不存在"错误

	cfg := &Config{
		Env:    getOr("ENV", "development"),
		Host:   getOr("HOST", "0.0.0.0"),
		APIKey: os.Getenv("API_KEY"), // 可选
	}

	port, err := strconv.Atoi(getOr("PORT", "5050"))
	if err != nil {
		return nil, fmt.Errorf("invalid PORT: %w", err)
	}
	cfg.Port = port

	// 必需字段：缺一个就报错，且把所有缺失的一起报出来（比逐个 fail 友好）
	required := []struct {
		name string
		dst  *string
	}{
		{"FANJIAO_SALT", &cfg.FanjiaoSalt},
		{"FANJIAO_BASE_URL", &cfg.FanjiaoBaseURL},
		{"FANJIAO_CV_BASE_URL", &cfg.FanjiaoCVBaseURL},
		{"FANJIAO_AUDIO_BASE_URL", &cfg.FanjiaoAudioBaseURL},
		{"NOTION_TOKEN", &cfg.NotionToken},
		{"NOTION_DATA_SOURCE_ID", &cfg.NotionDataSourceID},
	}
	var missing []string
	for _, r := range required {
		v := os.Getenv(r.name)
		if v == "" {
			missing = append(missing, r.name)
			continue
		}
		*r.dst = v
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required env: %v", missing)
	}

	return cfg, nil
}

// IsDev 是否为开发环境（用于决定要不要开 reload、详细日志等）。
func (c *Config) IsDev() bool {
	return c.Env != "production"
}

// getOr 取环境变量，空则返回默认值。
func getOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
