# YuriAudio2Notion-go

把 Fanjiao 平台上的百合广播剧 (Yuri radio drama) 元数据同步到 Notion 数据库的 webhook 服务,Go 重写版。

Notion 页面上配一个 button,按一下 → Notion 把 payload POST 到本服务 → 服务并发拉 Fanjiao 数据 (album / CV / audio) → 上传封面 → 把结果 PATCH 回该 Notion 页面。

## 状态

[`./YuriAudio2Notion/`](./YuriAudio2Notion/) Python 原版的 Go 重写,作者第一个非 trivial Go 项目,用于学 Go。**外部行为对齐 Python** (env 名 / Fanjiao 签名算法 / Notion 字段名常量),**内部结构按 Go 写**——见 `CLAUDE.md` "Mapping reference (Python → Go)"。

## 技术栈

| 层 | 选型 | 理由 |
|---|---|---|
| HTTP server | stdlib `net/http` | 项目规模不够引 chi / gin |
| Notion 客户端 | raw `net/http` | `jomei/notionapi` 锁死 `Notion-Version: 2022-06-28`,本项目目标 `2026-03-11` |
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
# 填入 Notion token / data_source_id, Fanjiao salt / base URLs
```

必填:
- `NOTION_TOKEN` — Notion integration token
- `NOTION_DATA_SOURCE_ID` — Notion 2025 改版后 database 下的 data source ID
- `FANJIAO_SALT`, `FANJIAO_BASE_URL`, `FANJIAO_CV_BASE_URL`, `FANJIAO_AUDIO_BASE_URL` — Fanjiao API 接入

可选:
- `API_KEY` — 不设则任何人能调 webhook (启动时打 warn);设了的话请求需带 `YURI-API-KEY` header 或 `api_key` query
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

> 路径名和 Python 版**故意不同**: Python 沿用 Notion UI 的 "data source" / "song" 术语,语义不够准确。详见 `CLAUDE.md` "Diverged on purpose"。

## Docker

```bash
docker compose up -d --build      # build + 启动
docker compose logs -f yuri_webhook
docker compose down               # 停止 (./data 保留)
docker compose down -v            # 连 ./data 一起清掉
```

镜像是 multi-stage build (`golang:1.25-alpine` → `alpine:3.20`),~10MB。`./data` 挂载是为了**持久化 cover cache**——见下。

## Cover cache

Notion 的 file uploads 一旦创建无法删除,失败/重复上传会在 integration 的存储空间留孤儿。本服务把 `canonical_url → file_upload_id` 映射持久化到 `cover_cache.json`,每次同步先查 cache + 校验有效性,命中则直接复用,不再重传。

文件位置:

| 启动方式 | 路径 |
|---|---|
| `go run ./cmd/server` | `<执行目录>/cover_cache.json` (通常是项目根) |
| `docker compose up` | 容器内 `/app/data/cover_cache.json`,宿主机 `./data/cover_cache.json` |

`cover_cache.json` 已 gitignore。容器内必须挂 volume,否则每次重启都会再产生孤儿。

## 在中国运行

`api.notion.com` 被 GFW 拦截 (典型现象: `wsarecv: An existing connection was forcibly closed by the remote host`)。设 `HTTPS_PROXY` 走代理:

```powershell
# PowerShell
$env:HTTPS_PROXY="http://127.0.0.1:7890"   # Clash 默认端口
go run ./cmd/server
```

Go 的 `http.DefaultTransport` 自动读 `HTTPS_PROXY`,代码不需要改。

Docker 容器里 `127.0.0.1` 是容器自身,**不是宿主机** — 用 `host.docker.internal` 并在 Clash "Allow LAN" 打勾,再在 `compose.yml` 的 `extra_hosts` 加 `host-gateway` 映射。详见 `learning.md` 踩坑章节。

Fanjiao 接口不需要代理直连即可。

## 项目结构

```
.
├── cmd/
│   ├── server/         HTTP server 入口 (graceful shutdown)
│   ├── probe/          Fanjiao album/CV smoke test
│   ├── audio_probe/    audio fetch + sync smoke test
│   └── sync_probe/     end-to-end: fanjiao → notion 全流程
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

## 文档

- [`CLAUDE.md`](./CLAUDE.md) — 项目导览 / 架构 / endpoint 详表 / Python → Go mapping
- [`learning.md`](./learning.md) — 作者 Go 学习日志,踩坑实录,Go 概念笔记
- [`.claude/skills/go-conventions/SKILL.md`](./.claude/skills/go-conventions/SKILL.md) — 本项目 Go 代码规约速查
- [`./YuriAudio2Notion/`](./YuriAudio2Notion/) — Python 原版,行为参考

## License

个人项目,暂未明确 license。如需复用请联系作者。
