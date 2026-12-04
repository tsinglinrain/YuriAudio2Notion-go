# internal/notion — cover image uploads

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
