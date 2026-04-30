// file_upload.go 封装 Notion File Upload API:
// https://developers.notion.com/reference/create-file
//
// 用 "external_url" 模式: 把 srcURL 交给 Notion, 让它自己去拉,
// Go 端不下载-上传中转——省 Go 服务带宽 + 国内连 api.notion.com
// 比连 Fanjiao CDN 慢，让 Notion 自己拉效率更高.
//
// 异步流程 (3 步):
//
//  1. CreateFileUpload(srcURL, filename) → 拿到 file_upload_id, status 通常是 "pending"
//  2. WaitForFileUpload(file_upload_id)  → 轮询 RetrieveFileUpload, 直到 "uploaded" / "failed"
//  3. 在 property body 用 UploadedFile(name, file_upload_id) 引用
//
// UploadFileFromURL 是 1+2 的便利封装, 直接返回最终 ID.
package notion

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// FileUpload 是 Notion file upload 资源的最小视图.
type FileUpload struct {
	ID               string            `json:"id"`
	Status           string            `json:"status"` // "pending" | "uploaded" | "failed"
	Filename         string            `json:"filename,omitempty"`
	FileImportResult *FileImportResult `json:"file_import_result,omitempty"` // 仅 status=failed 时有值
}

// FileImportResult 在 status=failed 时携带错误细节.
type FileImportResult struct {
	Type  string           `json:"type"` // "error" | "success"
	Error *FileImportError `json:"error,omitempty"`
}

// FileImportError 是 Notion 返回的导入错误结构.
type FileImportError struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

const (
	uploadPollInterval = 3 * time.Second // 轮询间隔
	uploadMaxWait      = 5 * time.Minute // 最大等待 (与 Python 版一致)
)

// CreateFileUpload 用 external_url 模式创建 file upload.
// 立即返回, status 通常是 "pending"——之后调 WaitForFileUpload 轮询直到完成.
// (偶尔 Notion 对小文件直接返回 "uploaded".)
func (c *Client) CreateFileUpload(ctx context.Context, srcURL, filename string) (*FileUpload, error) {
	body := H{
		"mode":         "external_url",
		"filename":     filename,
		"external_url": srcURL,
	}
	var out FileUpload
	if err := c.do(ctx, http.MethodPost, "/file_uploads", body, &out); err != nil {
		return nil, fmt.Errorf("create file upload: %w", err)
	}
	return &out, nil
}

// RetrieveFileUpload 查询某个 file upload 的当前状态. 用于轮询.
func (c *Client) RetrieveFileUpload(ctx context.Context, fileUploadID string) (*FileUpload, error) {
	var out FileUpload
	if err := c.do(ctx, http.MethodGet, "/file_uploads/"+fileUploadID, nil, &out); err != nil {
		return nil, fmt.Errorf("retrieve file upload: %w", err)
	}
	return &out, nil
}

// WaitForFileUpload 阻塞轮询直到 status="uploaded" (成功) 或 "failed" (失败).
//
// 退出条件 (按优先级):
//   - status="uploaded"     → 返回 (FileUpload, nil)
//   - status="failed"       → 返回 (nil, error 含 Notion 给的 message)
//   - 内部 5 分钟封顶超时   → 返回 (nil, timeout error)
//   - 调用方 ctx 取消       → 返回 (nil, ctx.Err())
func (c *Client) WaitForFileUpload(ctx context.Context, fileUploadID string) (*FileUpload, error) {
	// 派生一个内部最大等待时长——避免无限轮询.
	// 调用方 ctx 取消会先于这个触发, 不会冲突.
	deadlineCtx, cancel := context.WithTimeout(ctx, uploadMaxWait)
	defer cancel()

	for {
		fu, err := c.RetrieveFileUpload(deadlineCtx, fileUploadID)
		if err != nil {
			return nil, err
		}
		switch fu.Status {
		case "uploaded":
			return fu, nil
		case "failed":
			return nil, fileUploadError(fu)
		}
		// "pending" 或未知状态——等一会再查
		select {
		case <-time.After(uploadPollInterval):
			continue
		case <-deadlineCtx.Done():
			return nil, fmt.Errorf("wait for file upload %s: %w", fileUploadID, deadlineCtx.Err())
		}
	}
}

// UploadFileFromURL 一站式: 探测图片扩展名 + 创建 external_url 导入 + 轮询直到 uploaded
// → 返回 file_upload_id. 调用方拿到 ID 后用 UploadedFile(name, id) 包成 property.
//
// baseName 是不带扩展名的文件名 (如 "神龛第二季_cover" / "Shrine_horizontal"),
// 函数内部探测 srcURL 的真实图片格式后追加 ".png" / ".jpg".
//
// 失败原因可能是: 网络不通 / Notion 不能从 srcURL 拉到 / 文件超大 / 鉴权问题.
// 调用方一般 best-effort 处理: 失败了就不写 cover 字段, 不阻塞其他字段更新.
func (c *Client) UploadFileFromURL(ctx context.Context, srcURL, baseName string) (string, error) {
	ext := detectImageExt(ctx, srcURL)
	filename := baseName + "." + ext

	fu, err := c.CreateFileUpload(ctx, srcURL, filename)
	if err != nil {
		return "", err
	}
	if fu.Status == "uploaded" {
		return fu.ID, nil // 偶发: Notion 直接返回完成 (小文件/已缓存)
	}
	final, err := c.WaitForFileUpload(ctx, fu.ID)
	if err != nil {
		return "", err
	}
	return final.ID, nil
}

// fileUploadError 把 Notion 失败响应里的 message 提取成可读的 Go error.
func fileUploadError(fu *FileUpload) error {
	if fu.FileImportResult != nil && fu.FileImportResult.Error != nil {
		return fmt.Errorf("file upload %s failed: %s",
			fu.ID, fu.FileImportResult.Error.Message)
	}
	return errors.New("file upload " + fu.ID + " failed (no detail)")
}

// detectImageExt 通过读 srcURL 前 512 字节的"魔术数"判定图片格式.
// 这与 Python 版 image_upload.py 的 _detect_image_format 是同一个套路.
//
// 用 Range: bytes=0-511 让 CDN 只发前 512 字节; CDN 不支持 Range 也没事
// (会发整个文件), 反正 io.ReadFull 读够 512 就关连接.
//
// 返回不带点的扩展名 ("png" / "jpg"); 任何失败/未识别 → 兜底 "png"
// (Fanjiao 封面以 PNG 居多, 这是合理默认).
func detectImageExt(ctx context.Context, srcURL string) string {
	const fallback = "png"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srcURL, nil)
	if err != nil {
		return fallback
	}
	req.Header.Set("Range", "bytes=0-511")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fallback
	}
	defer resp.Body.Close()

	var buf [512]byte
	n, _ := io.ReadFull(resp.Body, buf[:])
	if n == 0 {
		return fallback
	}

	// http.DetectContentType 用 WHATWG mime sniff 算法, 比手写 magic-byte
	// 健壮: 自动跳过 BOM / 多种 PNG/JPG 子格式 / 各种边角情况.
	switch http.DetectContentType(buf[:n]) {
	case "image/png":
		return "png"
	case "image/jpeg":
		return "jpg" // 注意: Notion / Python 版用 jpg 不是 jpeg
	default:
		return fallback
	}
}
