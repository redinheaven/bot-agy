package telegram

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	inboxDirName       = ".inbox"
	maxAttachmentBytes = 20 * 1024 * 1024 // 20 MiB (Telegram Bot API download limit)
)

// sanitizeFilename strips directory separators and OS-illegal characters,
// returning a safe single-segment filename.
func sanitizeFilename(raw string) string {
	// Normalize Windows backslashes so filepath.Base works identically on all OSes.
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	base := filepath.Base(normalized)

	var sb strings.Builder
	for _, r := range base {
		switch {
		case r < 0x20 || r == 0x7f:
			continue
		case strings.ContainsRune(`<>:"/\|?*`, r):
			sb.WriteRune('_')
		default:
			sb.WriteRune(r)
		}
	}

	cleaned := strings.Trim(sb.String(), " .")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "file.bin"
	}

	runes := []rune(cleaned)
	if len(runes) > 100 {
		ext := filepath.Ext(cleaned)
		extRunes := []rune(ext)
		if len(extRunes) > 0 && len(extRunes) < 20 {
			cleaned = string(runes[:100-len(extRunes)]) + ext
		} else {
			cleaned = string(runes[:100])
		}
	}
	return cleaned
}

// downloadAttachment fetches fileURL using client and saves it strictly under
// <workspaceDir>/.inbox/<timestamp>_<safeName>. Returns the workspace-relative path.
func downloadAttachment(
	ctx context.Context,
	client *http.Client,
	fileURL string,
	workspaceDir string,
	originalName string,
) (string, error) {
	inboxDir := filepath.Join(workspaceDir, inboxDirName)
	if err := os.MkdirAll(inboxDir, 0o700); err != nil {
		return "", fmt.Errorf("create inbox dir: %w", err)
	}

	safeName := sanitizeFilename(originalName)
	fileName := fmt.Sprintf("%s_%s", time.Now().Format("20060102_150405"), safeName)
	destPath := filepath.Join(inboxDir, fileName)

	rel, err := filepath.Rel(workspaceDir, destPath)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("unsafe destination path")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL, nil)
	if err != nil {
		return "", fmt.Errorf("build download request: %w", err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download file: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
	}

	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("create local file: %w", err)
	}

	written, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxAttachmentBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return "", fmt.Errorf("write local file: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return "", fmt.Errorf("close local file: %w", closeErr)
	}
	if written > maxAttachmentBytes {
		_ = os.Remove(destPath)
		return "", fmt.Errorf("attachment exceeds 20 MiB limit")
	}

	return filepath.ToSlash(rel), nil
}

// buildAttachmentPrompt constructs the prompt passed to agy for an uploaded file.
func buildAttachmentPrompt(relPath, caption string) string {
	caption = strings.TrimSpace(caption)
	if caption != "" {
		return fmt.Sprintf("用户上传了文件：%s\n\n用户要求：%s", relPath, caption)
	}
	return fmt.Sprintf("用户上传了文件：%s\n请先读取该文件并简要说明内容，然后等待我的下一步指令。", relPath)
}
