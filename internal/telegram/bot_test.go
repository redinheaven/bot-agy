package telegram

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bot-agy/internal/runner"
)

func TestWhitelistFailClosed(t *testing.T) {
	r := runner.New("agy", []string{"-p"}, ".", time.Minute)

	// Unconfigured (0) must reject all chat IDs, including 0.
	unconfigured := New("tok", 0, r)
	if unconfigured.isAllowed(0) || unconfigured.isAllowed(12345) {
		t.Fatal("unconfigured bot must reject all chat IDs")
	}

	// Single allowed chat ID must accept only exact match.
	bot := New("tok", 123456789, r)
	if !bot.isAllowed(123456789) {
		t.Fatal("authorized chat ID should be allowed")
	}
	if bot.isAllowed(987654321) || bot.isAllowed(0) || bot.isAllowed(-123456789) {
		t.Fatal("unauthorized chat ID should be rejected")
	}
}

func TestFormatResult(t *testing.T) {
	got := formatResult(runner.Result{Output: "done", Duration: 2 * time.Second}, nil)
	if got != "done" {
		t.Errorf("normal output = %q, want %q", got, "done")
	}

	empty := formatResult(runner.Result{Duration: time.Second}, nil)
	if !strings.Contains(empty, "无文本输出") {
		t.Errorf("empty output = %q, expected notice", empty)
	}

	cancelled := formatResult(runner.Result{Cancelled: true, Duration: 3 * time.Second}, nil)
	if !strings.Contains(cancelled, "任务已取消") {
		t.Errorf("cancelled = %q, expected cancel notice", cancelled)
	}

	failed := formatResult(runner.Result{}, errors.New("exec failed"))
	if !strings.Contains(failed, "执行失败") {
		t.Errorf("failed = %q, expected error notice", failed)
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd":             "passwd",
		`C:\Windows\System32\calc.exe`: "calc.exe",
		"report:2026?.pdf":             "report_2026_.pdf",
		"测试图片.png":                     "测试图片.png",
		"   ...  ":                     "file.bin",
		"":                             "file.bin",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDownloadAttachmentAndPrompt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("sample-file-content"))
	}))
	defer srv.Close()

	ws := t.TempDir()
	relPath, err := downloadAttachment(context.Background(), srv.Client(), srv.URL+"/test.txt", ws, "../../notes.txt")
	if err != nil {
		t.Fatalf("downloadAttachment failed: %v", err)
	}
	if !strings.HasPrefix(relPath, ".inbox/") || !strings.HasSuffix(relPath, "_notes.txt") {
		t.Fatalf("unexpected relPath: %q", relPath)
	}

	fullPath := filepath.Join(ws, filepath.FromSlash(relPath))
	data, err := os.ReadFile(fullPath)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if string(data) != "sample-file-content" {
		t.Errorf("saved content = %q, want sample-file-content", string(data))
	}

	withCaption := buildAttachmentPrompt(relPath, "请总结这份笔记")
	if !strings.Contains(withCaption, relPath) || !strings.Contains(withCaption, "请总结这份笔记") {
		t.Errorf("unexpected prompt with caption: %q", withCaption)
	}

	noCaption := buildAttachmentPrompt(relPath, "")
	if !strings.Contains(noCaption, relPath) || !strings.Contains(noCaption, "请先读取该文件") {
		t.Errorf("unexpected prompt without caption: %q", noCaption)
	}
}
