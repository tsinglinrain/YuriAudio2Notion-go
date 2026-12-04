# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project context

This repository is a **Go-language rewrite** of the Python project at `./YuriAudio2Notion/` — the user's first non-trivial Go project, used as a vehicle to learn Go while reproducing a known-good design. **`./YuriAudio2Notion/` is a read-only reference — never modify it.**

- **HTTP server**: stdlib `net/http` only (no framework; `chi` / `gin` were considered and rejected for being unnecessary at this scale)
- **Notion**: raw `net/http` against the REST API (no SDK; `jomei/notionapi` was rejected because it pins `Notion-Version: 2022-06-28` and this project targets 2026-03-11)
- **Concurrency**: `golang.org/x/sync/errgroup` for the parallel Fanjiao Album + CV fetch
- **Logging**: `log/slog` (stdlib, structured) — text handler in dev, JSON in prod
- **Config**: `github.com/joho/godotenv` + a struct, fail-fast validated at startup

The Python source remains the **behavioral reference** — endpoints, env-var contract, and Notion field semantics are authoritative; internal Go structure intentionally diverges to follow Go idioms.

## Working style

The user is **learning Go by doing** while building this rewrite. Conventions:

1. **Write complete Go code**, then explain the design choices — the user reads the code to learn from it. When porting from Python, write Go-idiomatic structure rather than a line-by-line translation.
2. **Maintain `./learning.md`** — append, don't rewrite. When teaching a concept, diagnosing a mistake, or making a Go-specific design decision, append to the appropriate section (e.g. *基础语法*, *类型系统与面向对象*, *并发*, *HTTP 服务端*, *JSON & struct tags*, *测试*). Keep entries short: the rule + a code example + Python contrast where useful.
3. **Edit `CLAUDE.md`, `learning.md`, `README.md`, `.gitignore`, and other meta files freely** — those are not "the code".
4. **Don't suggest GOPROXY mirrors** — user has good network and finds the suggestion noisy.
5. **Idiomatic Go over Python parity** — internal structure should follow Go conventions; only external behavior (endpoints, env-var names, signature algorithm) needs to match Python.

## Webhook endpoints

Routes live in `internal/api/server.go`. **Intentionally not implemented** (Python had them, deemed over-engineered, removed from scope):
- `/webhook-page` — read URL from header
- `/webhook-url` — read URL from body

## Behaviour preserved from Python

- **Fanjiao request signature**: `md5(query_params + FANJIAO_SALT)` sent as the `signature` header (`internal/fanjiao/client.go`).
- **Env-var names** exactly as in `.env.template`: `FANJIAO_SALT`, `FANJIAO_BASE_URL`, `FANJIAO_CV_BASE_URL`, `FANJIAO_AUDIO_BASE_URL`, `NOTION_TOKEN`, `API_KEY`, `ENV`, `PORT`.
- **Notion field names** exactly as the live Notion database (`internal/notionfields/album.go` + `audio.go`).
- **Description parsing rules** mirror `app/services/description_album_parser.py` and `app/services/description_audio_parser.py`.

Webhook 路由名 (`/webhook-album*` / `/webhook-audio*` / `/webhook-debug`) 与 Python 一致; Notion 按钮里配置的 URL 也用这些名字。

## Docker

`Dockerfile` is multi-stage (golang:1.25-alpine builder → alpine runtime, ~10MB final). The binary is statically linked (`CGO_ENABLED=0`) so the runtime image needs only `ca-certificates` for HTTPS. Cover cache lives in `/app/data/cover_cache.json`, mounted to `./data` on the host — without this volume, every container restart would create new orphan `file_upload_id`s in the Notion integration. Compose reads env vars from a sibling `.env` file (same `.env` you use for `go run ./cmd/server`); set `HTTPS_PROXY=http://host.docker.internal:7890` there to route through Clash on the host.

The builder stage uses `FROM --platform=$BUILDPLATFORM` + `GOOS=$TARGETOS GOARCH=$TARGETARCH`, so multi-arch images cross-compile natively instead of running `go build` under QEMU. The `VERSION` build-arg is injected into `internal/api.appVersion` via `-ldflags -X` — it **must stay a `var`** (`-X` silently ignores `const`).

## Running against Notion API from China

`api.notion.com` is GFW-blocked (typical symptom: `wsarecv: An existing connection was forcibly closed by the remote host`, see `learning.md`). Set `HTTPS_PROXY` env var before running anything that hits Notion:

```powershell
# PowerShell
$env:HTTPS_PROXY="http://127.0.0.1:7890"   # Clash default port
go run ./cmd/server
```

Go's `http.DefaultTransport` reads `HTTPS_PROXY` automatically — no code change needed.

## Cover image uploads

Design and invariants live in `internal/notion/CLAUDE.md` (loaded when working under `internal/notion/`). The rule that matters everywhere: **the cover cache is required, not optional** — Notion integrations cannot delete `file_upload_id`s, so re-uploading the same cover leaks storage. Upload covers through `CoverCache.Upload`, not `Client.UploadFileFromURL` directly.

## Mapping reference (Python → Go)

| Python | Go (chosen) |
|---|---|
| FastAPI + uvicorn | stdlib `net/http` + custom `internal/api` package |
| Pydantic models | plain structs with `json:"..."` tags (no separate validator; field-presence checks in handler) |
| `httpx.AsyncClient` (singleton) | `*http.Client` reused, `Timeout` set explicitly |
| `asyncio.gather` | `golang.org/x/sync/errgroup` (`g.Go(...)` + `g.Wait()`) |
| `python-dotenv` + `os.getenv` | `github.com/joho/godotenv` + `os.Getenv`, parsed once into `Config` struct |
| `notion-client` Python SDK | raw `net/http` (`internal/notion/client.go`) |
| `StrEnum` for Notion field names | `type AlbumField string` + `const(...)` block |
| `@decorator` for auth | middleware function `func(http.Handler) http.Handler` + `chain(...)` combinator |
| `logging` module | `log/slog` (stdlib, structured) |
| `try/except` exception flow | explicit `if err != nil { return ... }` |

For Python reference details (when verifying parity), see `./YuriAudio2Notion/CLAUDE.md`.
