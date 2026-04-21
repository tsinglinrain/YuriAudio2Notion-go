# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project context

This repository is a **Go-language rewrite** of the Python project at `./YuriAudio2Notion/`. It is the user's first non-trivial Go project, used as a vehicle to learn the language while reproducing a known-good design.

- The Python source is the **reference implementation** — its behaviour, endpoints, env-var contract, and Notion field semantics are authoritative. Read `./YuriAudio2Notion/CLAUDE.md` and `./YuriAudio2Notion/docs/ARCHITECTURE.md` before changing the Go port.
- Go module: `github.com/tsinglinrain/yuriaudio2notion-go` (Go 1.26). Initialised on 2026-04-20.
- HTTP framework / Notion SDK: **not yet chosen**. Layout decisions (`cmd/`, `internal/`, etc.) are still open — do not guess; ask the user before introducing one.

## Working style for this repo

The user is **learning Go by doing**. They have asked specifically:

1. **Do not auto-write or auto-edit Go source code.** When they ask "how do I do X?", answer with the *command*, the *idiomatic Go construct*, or the *step-by-step plan* — not a finished file. They want to type the code themselves.
2. **Maintain `./learning.md`.** Every time you teach a concept, the user makes a mistake, or you diagnose an error together, append a dated entry to `./learning.md`. Group entries by topic (e.g. *modules & packages*, *errors & panics*, *goroutines & channels*, *HTTP server*, *JSON & struct tags*, *context*, *testing*). Keep entries short: the symptom / what was tried / why it failed / the fix or rule.
3. Editing `CLAUDE.md`, `learning.md`, `README.md`, `.gitignore`, and other meta files is fine without asking — those are not "the code".

## Mapping from the Python reference to Go

The port should preserve the Python project's layered architecture (`utils → clients → services → core → api`) and its public webhook contract. Likely Go counterparts (open for discussion with the user — do not commit to one without asking):

| Python | Likely Go counterpart |
|---|---|
| FastAPI + uvicorn | `net/http` + `chi` / `gin` / `echo` |
| Pydantic models | plain structs with `json:"..."` tags + a validator |
| `httpx.AsyncClient` (singleton) | a shared `*http.Client` (re-used, with timeout) |
| `asyncio.gather` | `errgroup.Group` or a `sync.WaitGroup` + buffered channel |
| `python-dotenv` + `os.getenv` | `github.com/joho/godotenv` + `os.Getenv`, parsed once into a config struct |
| `notion-client` Python SDK | `github.com/jomei/notionapi` (or raw `net/http` against the REST API) |
| `StrEnum` for Notion field names | typed `string` constants in a `notionfields` package |
| Logging via `logging` module | `log/slog` (stdlib, structured) |

**Behaviour that must be preserved on the Go side:**

- All seven webhook endpoints listed in `./YuriAudio2Notion/CLAUDE.md` (paths, payload shape, header/query auth via `YURI-API-KEY` / `api_key`, the `data_source_id` override extracted from `request.data["parent"]["data_source_id"]`).
- The Fanjiao request signature: `md5(query_params + FANJIAO_SALT)` sent as the `signature` header (see `app/clients/fanjiao.py`).
- Env-var names exactly as in `.env.template` (`FANJIAO_SALT`, `FANJIAO_BASE_URL`, `FANJIAO_CV_BASE_URL`, `FANJIAO_AUDIO_BASE_URL`, `NOTION_TOKEN`, `NOTION_DATA_SOURCE_ID`, `API_KEY`, `ENV`, `PORT`).
- The two parallel pipelines (Album / Audio) — keep them as separate processors/services in Go too.

## Commands

Once `go mod init` has been run (suggest the module path `github.com/<user>/yuriaudio2notion-go` or similar — confirm with the user), the standard cycle will be:

```bash
go mod tidy            # sync deps after editing imports
go build ./...         # compile everything
go run ./cmd/server    # run the webhook server (path TBD when layout is chosen)
go test ./...          # run all tests
go test -run TestName ./path/to/pkg   # run a single test
go vet ./...           # static checks
gofmt -w .             # format (or: goimports -w .)
```

For the Python reference (when verifying parity), see `./YuriAudio2Notion/CLAUDE.md`.

## Repository layout

```
.
├── CLAUDE.md              # this file
├── learning.md            # running learning log — append, don't rewrite
└── YuriAudio2Notion/      # Python reference implementation (do not modify)
```

The Go code itself does not exist yet; when it is added, update this section to describe the chosen layout (`cmd/`, `internal/`, etc.).
