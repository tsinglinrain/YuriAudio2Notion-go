# YuriAudio2Notion-go 使用指南

用 Go 重写的 webhook 服务,把 Fanjiao 平台百合广播剧 (Yuri radio drama) 元数据同步到 Notion 数据库。

`Notion Data Source` 页面上增添一个 `button` property,按一下 → Notion 把 payload POST 到本服务 → 服务并发拉 Fanjiao 数据 (album / CV / audio) → 上传封面 → 把结果 PATCH 回该 Notion 页面。

## 状态

[`YuriAudio2Notion`](https://github.com/tsinglinrain/YuriAudio2Notion) Python 原版的 Go 重写,作者第一个有点规模的 Go 项目,用于学 Go。**外部行为对齐 Python** (env 名 / Fanjiao 签名算法 / Notion 字段名常量),**内部结构按 Go 写**——见 `CLAUDE.md` "Mapping reference (Python → Go)"。

感谢Claude的辅助。

## 技术栈

| 层 | 选型 | 理由 |
|---|---|---|
| HTTP server | `main`: stdlib `net/http`<br>`feat/gin`: `gin-gonic/gin` | `main` 规模小,stdlib 足够;`feat/gin` 是学 gin 的练习分支,为以后更大的后端打底。两者都由 `http.Server` 承载,超时 / graceful shutdown 一致 |
| Notion 客户端 | raw `net/http` | `jomei/notionapi` 一直没更新, 锁死 `Notion-Version: 2022-06-28`,本项目目标 `2026-03-11` |
| 并发拉取 | `golang.org/x/sync/errgroup` | Album + CV 并发,任一失败立刻 cancel 另一路 |
| 日志 | `log/slog` | dev = text, prod = json |
| 配置 | `github.com/joho/godotenv` + struct | 启动时 fail-fast 校验 |

## 快速开始

### 1. 依赖

Go 1.25+。

```bash
go mod download
```

### 2. 配置 `.env`

```bash
cp .env.template .env
# 填入 Notion token, Fanjiao salt / base URLs
```

必填:
- `NOTION_TOKEN` — Notion integration token
- `FANJIAO_SALT`, `FANJIAO_BASE_URL`, `FANJIAO_CV_BASE_URL`, `FANJIAO_AUDIO_BASE_URL` — Fanjiao API 接入

可选:
- `API_KEY` — 未设置则 webhook 无鉴权 (启动时 warn);设置后请求需带 `YURI-API-KEY` header 或 `api_key` query
- `ENV` — `development` (default) / `production`,影响 slog handler 格式
- `PORT` — 默认 `5050`

### 3. 跑服务

```bash
go run ./cmd/server
# → listening on :5050
```

或直接 build:

```bash
go build -o yuri-server ./cmd/server
./yuri-server
```

## Webhook 端点

所有 webhook 端点都走 `API_KEY` 鉴权 (如有设置)。

| 路径 | 用途 | 读取 |
|---|---|---|
| `GET /` | hello | — |
| `GET /health` | 健康检查 (返 version / env / uptime) | — |
| `POST /webhook-album` | 专辑全量同步 | `FanjiaoAlbumID` (number) |
| `POST /webhook-album-update` | 专辑部分字段同步 | `FanjiaoAlbumID` + `Update_selection` (multi-select) |
| `POST /webhook-audio` | 单集音频全量同步 | `Audio_URL` (从 URL 的 query string 解出 `album_id` / `audio_id`) |
| `POST /webhook-audio-update` | 单集音频部分字段同步 | `Audio_URL` + `UpdateAudioSelection` (multi-select) |
| `POST /webhook-debug` | 通用调试端点 (打 log + echo 原 payload) | full payload |

Notion 按钮配置: URL 填 `https://你的服务地址:5050/webhook-album` 之类,header 加 `YURI-API-KEY: <你的-API_KEY>`。

> 路径名与 Python 版**一致**,Notion 按钮里的 URL 可以直接沿用。Python 版的 `/logs/stream` 未移植。

## Docker

```bash
docker compose up -d --build      # build + 启动
docker compose logs -f yuri_webhook
docker compose down               # 停止 (./data 保留)
docker compose down -v            # 连 ./data 一起清掉
```

镜像是 multi-stage build (`golang:1.25-alpine` → `alpine:3.20`),~10MB。`./data` 挂载是为了**持久化 cover cache**——见下。

### 直接用 Docker Hub 上的镜像

GitHub Actions (`.github/workflows/docker.yml`) 自动构建 `linux/amd64` + `linux/arm64` 镜像并推送到 Docker Hub:

| 触发 | 镜像 tag |
|---|---|
| push 到 `main` | `latest`, `sha-<7位commit>` |
| push tag `v1.2.3` | `1.2.3`, `1.2`, `latest` |
| PR → `main` | 只构建不推送 |

不想本地构建时,把 `compose.yml` 里的 `build:` 段删掉 (或直接用 `docker compose pull`),再 `docker compose up -d`。`/health` 返回的 `version` 就是镜像对应的版本 (tag 构建为 `1.2.3`,main 构建为 `dev-<sha>`)。

发版:

```bash
git tag v0.2.0
git push origin v0.2.0
```

首次启用需要在 GitHub 仓库 Settings → Secrets and variables → Actions 配置 variable `DOCKERHUB_USERNAME` 和 secret `DOCKERHUB_TOKEN` (Docker Hub Personal Access Token,Read & Write 权限)。

## Cover cache

Notion file_upload 创建后无法删除,重复上传会在 integration 存储里留孤儿。本服务把 `url → file_upload_id` 持久化到 `cover_cache.json` 避免重传。位置:

- 本地运行: `<执行目录>/cover_cache.json` (通常是项目根)
- 容器运行: `/app/data/cover_cache.json`,宿主机 `./data/cover_cache.json`

容器必须挂 volume,否则每次重启都会产生孤儿。详细机制见 `CLAUDE.md` "Cover cache" 章节。

## 在中国运行

`api.notion.com` 被 GFW 拦截 (典型现象: `wsarecv: An existing connection was forcibly closed by the remote host`)。设 `HTTPS_PROXY` 走代理:

```powershell
# PowerShell
$env:HTTPS_PROXY="http://127.0.0.1:7890"   # Clash 默认端口
go run ./cmd/server
```

Go 的 `http.DefaultTransport` 自动读 `HTTPS_PROXY`,代码不需要改。

Docker 容器里 `127.0.0.1` 是容器自身,**不是宿主机**。用 `host.docker.internal` 访问宿主,Clash 需勾 "Allow LAN",`compose.yml` 加 `extra_hosts: host-gateway` 映射。详见 `learning.md` 踩坑章节。

Fanjiao 接口直连即可,不需要代理。

## 项目结构

```
.
├── cmd/
│   ├── server/         HTTP server 入口 (graceful shutdown)
│   ├── probe/          Fanjiao album/CV smoke test
│   ├── audio_probe/    audio fetch + sync smoke test
│   ├── sync_probe/     end-to-end: fanjiao → notion 全流程
│   └── simulate/       模拟 Notion 按钮点击,POST payload 到本地 webhook
│                       (示例: notion_webhook_info.example.json)
├── internal/
│   ├── api/            HTTP server + 路由 + middleware + payload structs
│   ├── config/         env-var loader (fail-fast)
│   ├── fanjiao/        Fanjiao client + service + description 解析器
│   ├── notion/         Notion client + property builders + cover cache
│   └── notionfields/   Notion 字段名常量 (AlbumField / AudioField)
├── YuriAudio2Notion/   Python 原版 (只读参考,不动)
├── CLAUDE.md           面向 Claude Code 的项目导览
├── learning.md         作者 Go 学习日志 (踩坑 / 概念 / 决策)
├── .claude/skills/     Claude Code 工程内规约 skill
├── Dockerfile          multi-stage build
└── compose.yml         service def + ./data 挂载
```

## 测试

```bash
go test ./...                # 全跑
go test -v ./internal/fanjiao
go test -cover ./...         # 覆盖率
```

当前覆盖: `internal/fanjiao` ~54%,`internal/notion` ~26%。`internal/api` 暂无测试。
