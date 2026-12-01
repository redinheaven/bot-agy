package telegram

import (
	"errors"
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
