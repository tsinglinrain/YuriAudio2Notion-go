# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project context

This repository is a **Go-language rewrite** of the Python project at `./YuriAudio2Notion/` — the user's first non-trivial Go project, used as a vehicle to learn Go while reproducing a known-good design.

- **Module**: `github.com/tsinglinrain/yuriaudio2notion-go` (Go 1.25, initialized 2026-04-20)
- **HTTP server**: `github.com/gin-gonic/gin` on branch `feat/gin` (learning exercise — user wants a gin foundation for future, larger backends). `main` stays on stdlib `net/http`; the trade-off analysis is in `learning.md` → *要不要换 gin？*. `*gin.Engine` is still served via a plain `http.Server`, so timeouts / graceful shutdown are unchanged.
- **Notion**: raw `net/http` against the REST API (no SDK; `jomei/notionapi` was rejected because it pins `Notion-Version: 2022-06-28` and this project targets 2026-03-11)
- **Concurrency**: `golang.org/x/sync/errgroup` for the parallel Fanjiao Album + CV fetch
- **Logging**: `log/slog` (stdlib, structured) — text handler in dev, JSON in prod
- **Config**: `github.com/joho/godotenv` + a struct, fail-fast validated at startup

The Python source remains the **behavioral reference** — endpoints, env-var contract, and Notion field semantics are authoritative; internal Go structure intentionally diverges to follow Go idioms.

## Working style

The user is **learning Go by doing** while building this rewrite. Conventions:

1. **Write complete Go code**, then explain the design choices — the user reads the code to learn from it. When porting from Python, write Go-idiomatic structure rather than a line-by-line translation.
2. **Maintain `./learning.md`.** When teaching a concept, diagnosing a mistake, or making a Go-specific design decision, append to the appropriate section (e.g. *基础语法*, *类型系统与面向对象*, *并发*, *HTTP 服务端*, *JSON & struct tags*, *测试*). Keep entries short: the rule + a code example + Python contrast where useful.
3. **Edit `CLAUDE.md`, `learning.md`, `README.md`, `.gitignore`, and other meta files freely** — those are not "the code".
4. **Don't suggest GOPROXY mirrors** — user has good network and finds the suggestion noisy.
5. **Idiomatic Go over Python parity** — internal structure should follow Go conventions; only external behavior (endpoints, env-var names, signature algorithm) needs to match Python.

## Architecture

Layered, dependencies flow upward:

```
config ─→ fanjiao.Client ─→ fanjiao.Service ─┐
                                              ├─→ api.Server ─→ cmd/server
config ─→ notion.Client ─────────────────────┘
notionfields                                  (used by both api & notion mappers)
```

Two parallel pipelines mirror the Python reference:

- **Album pipeline**: `fanjiao.Service.FetchAlbumPackage` (concurrent Album + CV fetch via `errgroup` + local description parse) → `notion.BuildAlbumProperties` → `notion.Client.UpdatePage`
- **Audio pipeline**: `fanjiao.Service.FetchAudioPackage` (Audios fetch + `FindAudio` filter + audio description parse) → `notion.BuildAudioProperties` → `notion.Client.UpdatePage`

`internal/api` orchestrates: each webhook handler decodes the Notion payload, extracts IDs via shared `extractAlbumID` / `extractAudioIDs` helpers, calls the appropriate fanjiao service, maps to Notion properties (full or `notion.Subset`-filtered), and PATCHes the page.

## Webhook endpoints

All require `YURI-API-KEY` header or `api_key` query when `API_KEY` is set in env. Implemented in `internal/api/server.go`:

| Endpoint | Method | Reads from payload | Action |
|---|---|---|---|
| `/` | GET | — | Hello string |
| `/health` | GET | — | Status + version + uptime + env |
| `/webhook-album` | POST | `FanjiaoAlbumID` (number) | Full album sync |
| `/webhook-album-update` | POST | `FanjiaoAlbumID`, `Update_selection` (multi_select) | Partial album sync |
| `/webhook-debug` | POST | full payload | Log + echo (for inspecting Notion's payload shape; not album-specific) |
| `/webhook-audio` | POST | `Audio_URL` (url; parsed for `album_id` / `audio_id` query params) | Full audio sync |
| `/webhook-audio-update` | POST | `Audio_URL`, `UpdateAudioSelection` | Partial audio sync |

**Intentionally not implemented** (Python had them, deemed over-engineered, removed from scope):
- `/webhook-page` — read URL from header
- `/webhook-url` — read URL from body

## Behaviour preserved from Python

- **Fanjiao request signature**: `md5(query_params + FANJIAO_SALT)` sent as the `signature` header (`internal/fanjiao/client.go`).
- **Env-var names** exactly as in `.env.template`: `FANJIAO_SALT`, `FANJIAO_BASE_URL`, `FANJIAO_CV_BASE_URL`, `FANJIAO_AUDIO_BASE_URL`, `NOTION_TOKEN`, `API_KEY`, `ENV`, `PORT`.
- **Notion field names** exactly as the live Notion database (`internal/notionfields/album.go` + `audio.go`).
- **Description parsing rules** mirror `app/services/description_album_parser.py` and `app/services/description_audio_parser.py`.

Webhook 路由名 (`/webhook-album*` / `/webhook-audio*` / `/webhook-debug`) 与 Python 一致; Notion 按钮里配置的 URL 也用这些名字。

## Repository layout

```
.
├── CLAUDE.md              # this file
├── learning.md            # running Go learning log — append, don't rewrite
├── README.md              # English entry point: doc index + license
├── LICENSE                # Apache-2.0
├── docs/
│   └── guide.md           # 中文使用指南 (quick start / env / endpoints / Docker / proxy)
├── .github/workflows/
│   └── docker.yml         # CI: build linux/amd64+arm64 image, push to Docker Hub
├── Dockerfile             # multi-stage build, alpine runtime
├── compose.yml            # docker compose service def, mounts ./data for cover cache
├── .dockerignore
├── go.mod / go.sum
├── .env / .env.template   # .env is gitignored
├── cmd/
│   ├── server/            # main HTTP server entrypoint (graceful shutdown)
│   ├── probe/             # CLI smoke test for fanjiao.Client (album/CV/audios)
│   ├── audio_probe/       # CLI smoke test for audio fetch
│   ├── sync_probe/        # end-to-end smoke: fetch fanjiao → write Notion
│   └── simulate/          # 模拟 Notion 按钮点击，POST JSON 到本地 webhook
├── internal/
│   ├── api/               # HTTP server
│   │   ├── server.go      # Server struct, routes, handlers
│   │   ├── middleware.go  # gin.HandlerFunc: VerifyAPIKey, LogRequests, Recover, DecoupleContext
│   │   └── payload.go     # Notion webhook payload structs
│   ├── config/            # env-var loader (fail-fast on missing required)
│   ├── fanjiao/           # Fanjiao API client + service + parsers
│   │   ├── client.go      # FetchAlbum / FetchCV / FetchAudios + sign
│   │   ├── types.go       # Album / CV / Audio + envelope[T]
│   │   ├── service.go     # FetchAlbumPackage / FetchAudioPackage
│   │   ├── description.go # ParseDescription (album)
│   │   ├── audio_description.go  # ParseAudioDescription (audio)
│   │   ├── audio.go       # FindAudio helper
│   │   ├── update_frequency.go
│   │   └── *_test.go      # description / audio_description / client / update_frequency
│   ├── notion/            # Notion API client + property builders
│   │   ├── client.go      # Client, UpdatePage
│   │   ├── file_upload.go # CreateFileUpload / WaitForFileUpload / UploadFileFromURL
│   │   ├── cover_cache.go # CoverCache (canonical_url → file_upload_id)
│   │   ├── property.go    # Title / RichText / Number / Select / MultiSelect / ...
│   │   ├── album.go       # BuildAlbumProperties + Subset
│   │   ├── audio.go       # BuildAudioProperties
│   │   └── *_test.go      # builder / client / cover_cache / property
│   └── notionfields/      # typed string constants (AlbumField, AudioField)
└── YuriAudio2Notion/      # Python reference implementation (do not modify)
```

## Commands

```bash
# Build / verify
go build ./...                          # compile everything
go vet ./...                            # static checks
gofmt -w . && goimports -w .            # format + organize imports
staticcheck ./...                       # optional, third-party

# Run
go run ./cmd/server                     # webhook server on :PORT
go run ./cmd/probe <album_id>           # Fanjiao album+CV probe
go run ./cmd/sync_probe <album_id> <page_id>  # end-to-end probe
go run ./cmd/simulate <endpoint> <json_file> # simulate Notion button click

# Test
go test ./...                           # all tests
go test -v ./internal/fanjiao           # one package, verbose
go test -run TestParseDescription ./internal/fanjiao   # one test
go test -cover ./...                    # coverage

# Dependencies
go mod tidy                             # sync go.mod after import edits
```

### Docker

```bash
docker compose up -d --build            # build image + start container
docker compose logs -f yuri_webhook     # follow logs
docker compose ps                       # check container status / health
docker compose down                     # stop + remove (volume kept)
docker compose down -v                  # also nuke ./data (cover cache)
```

`Dockerfile` is multi-stage (golang:1.25-alpine builder → alpine runtime, ~10MB final). The binary is statically linked (`CGO_ENABLED=0`) so the runtime image needs only `ca-certificates` for HTTPS. Cover cache lives in `/app/data/cover_cache.json`, mounted to `./data` on the host — without this volume, every container restart would create new orphan `file_upload_id`s in the Notion integration. Compose reads env vars from a sibling `.env` file (same `.env` you use for `go run ./cmd/server`); set `HTTPS_PROXY=http://host.docker.internal:7890` there to route through Clash on the host.

The builder stage uses `FROM --platform=$BUILDPLATFORM` + `GOOS=$TARGETOS GOARCH=$TARGETARCH`, so multi-arch images cross-compile natively instead of running `go build` under QEMU. The `VERSION` build-arg is injected into `internal/api.appVersion` via `-ldflags -X` — it **must stay a `var`** (`-X` silently ignores `const`).

### CI: Docker Hub image (`.github/workflows/docker.yml`)

| Trigger | Result |
|---|---|
| push to `main` | push `latest` + `sha-<short>`; `VERSION=dev-<short sha>` |
| push tag `v*.*.*` | push `X.Y.Z` + `X.Y` + `latest`; `VERSION=X.Y.Z` |
| PR → `main` | build only (no login, no push) |

Platforms `linux/amd64,linux/arm64`, layer cache in GHA (`type=gha`). Requires repo variable `DOCKERHUB_USERNAME` (variable, not secret — secrets get masked as `***` everywhere in logs, including the image name) and secret `DOCKERHUB_TOKEN` (Docker Hub PAT, Read & Write).

### Running against Notion API from China

`api.notion.com` is GFW-blocked (typical symptom: `wsarecv: An existing connection was forcibly closed by the remote host`, see `learning.md`). Set `HTTPS_PROXY` env var before running anything that hits Notion:

```powershell
# PowerShell
$env:HTTPS_PROXY="http://127.0.0.1:7890"   # Clash default port
go run ./cmd/server
```

Go's `http.DefaultTransport` reads `HTTPS_PROXY` automatically — no code change needed.

## Cover image uploads

Implemented via Notion's `external_url` mode (`internal/notion/file_upload.go`) — Notion fetches the image directly from the source URL, the Go service does **not** download or relay bytes:

1. `Client.CreateFileUpload(ctx, srcURL, filename)` — `POST /v1/file_uploads` with `mode: "external_url"`. Returns immediately with `status: "pending"`.
2. `Client.WaitForFileUpload(ctx, id)` — polls `GET /v1/file_uploads/{id}` every 3s until `status: "uploaded"` or `"failed"` (5min cap).
3. Reference the returned `file_upload_id` in property body via `notion.UploadedFile(name, id)`.

`Client.UploadFileFromURL(ctx, srcURL, baseName)` is the lower-level one-shot — detects ext via magic-byte sniff (`http.DetectContentType` on first 512 bytes), creates the upload, waits for completion, returns the ID.

**Why `external_url` over `single_part`**: For URL-sourced images (Fanjiao CDN), letting Notion pull saves a download/relay round-trip. The Go side just polls — no multipart/form-data plumbing. Mirrors `app/clients/image_upload.py` in the Python reference.

### Cover cache (`internal/notion/cover_cache.go`)

`*notion.CoverCache` persists `canonical_url → file_upload_id` to `./cover_cache.json` to avoid re-uploading the same image. **This is required, not optional** — Notion integrations cannot delete `file_upload_id`s, and Notion does not auto-clean failed/orphaned uploads. Re-uploading the same cover on every sync would leak storage in the integration's space.

`CoverCache.Upload(ctx, srcURL, baseName)` is the production entry point used by handlers and probes:

1. **Canonicalize URL** — strip everything from `?` onward (Fanjiao's `imageMogr2` query params are CDN transformers that downscale; stripping yields the full-resolution original AND normalizes the cache key so different transforms share one entry).
2. **Cache lookup** — if hit, validate via `Client.RetrieveFileUpload`. Reuse if `status == "uploaded"`; evict and re-upload otherwise.
3. **Cache miss / invalid** — call `Client.UploadFileFromURL`, persist the new ID.
4. **Persistence** — every `Set` / `Delete` writes `cover_cache.json` atomically (temp file + rename). `RWMutex` guards the in-memory map.

The cache file is gitignored. For Docker, mount a volume to the file's path so cache persists across container restarts.

### Best-effort policy

Handlers (`server.uploadAlbumCovers`, `uploadAudioCover`) treat upload failures as non-fatal — they log a warning, leave the cover ID empty, and `BuildAlbumProperties` / `BuildAudioProperties` skip writing the field. CDN hiccups don't block name/play/tags from updating.

For partial-update endpoints, the helpers take an optional `wantedFields map[string]bool` so we don't waste a poll on covers that aren't in the `Update_selection` set.

## Mapping reference (Python → Go)

| Python | Go (chosen) |
|---|---|
| FastAPI + uvicorn | gin (`feat/gin`) / stdlib `net/http` (`main`), served by `http.Server` |
| Pydantic models | plain structs with `json:"..."` tags; on `feat/gin` `c.ShouldBindJSON` + `binding:"required"` (go-playground/validator) for required fields, other checks in handler |
| `httpx.AsyncClient` (singleton) | `*http.Client` reused, `Timeout` set explicitly |
| `asyncio.gather` | `golang.org/x/sync/errgroup` (`g.Go(...)` + `g.Wait()`) |
| `python-dotenv` + `os.getenv` | `github.com/joho/godotenv` + `os.Getenv`, parsed once into `Config` struct |
| `notion-client` Python SDK | raw `net/http` (`internal/notion/client.go`) |
| `StrEnum` for Notion field names | `type AlbumField string` + `const(...)` block |
| `@decorator` for auth | `gin.HandlerFunc` middleware + `r.Group(...)` (on `main`: `func(http.Handler) http.Handler` + `chain(...)`) |
| `logging` module | `log/slog` (stdlib, structured) |
| `try/except` exception flow | explicit `if err != nil { return ... }` |

For Python reference details (when verifying parity), see `./YuriAudio2Notion/CLAUDE.md`.
