package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// TestHelperProcess is a self-invoked subprocess used exclusively by offline unit tests.
// It never touches agy or any external service.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("BOT_AGY_TEST_HELPER") != "1" {
		return
	}
	args := os.Args
	sep := -1
	for i, a := range args {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep < 0 || sep+1 >= len(args) {
		os.Exit(2)
	}
	mode := args[sep+1]
	prompt := ""
	if sep+2 < len(args) {
		prompt = args[sep+2]
	}

	switch mode {
	case "echo":
		wd, _ := os.Getwd()
		fmt.Printf("\x1b[32mWD=%s\x1b[0m\nPROMPT=%s\n", wd, prompt)
		os.Exit(0)
	case "sleep":
		time.Sleep(10 * time.Second)
		os.Exit(0)
	default:
		os.Exit(3)
	}
}

func TestStripANSI(t *testing.T) {
	raw := "\x1b]0;Window Title\x07\x1b[1;32mHello\x1b[0m\r\n\x1b[2KWorld\x1b[?25h"
	got := StripANSI(raw)
	want := "Hello\nWorld"
	if got != want {
		t.Fatalf("StripANSI() = %q, want %q", got, want)
	}
}

func TestChunkText(t *testing.T) {
	// Empty
	if got := ChunkText("", 4096); len(got) != 0 {
		t.Fatalf("expected nil/empty for empty input, got %v", got)
	}

	// Multi-byte UTF-8 boundary check (Chinese characters)
	text := strings.Repeat("测", 5000)
	chunks := ChunkText(text, TelegramMaxMessageRunes)
	if len(chunks) != 2 {
		t.Fatalf("len(chunks) = %d, want 2", len(chunks))
	}
	if len([]rune(chunks[0])) != TelegramMaxMessageRunes {
		t.Errorf("chunk[0] runes = %d, want %d", len([]rune(chunks[0])), TelegramMaxMessageRunes)
	}
	if chunks[0]+chunks[1] != text {
		t.Errorf("concatenated chunks do not match original text")
	}

	// Newline-aware splitting
	lines := strings.Repeat("abcdefghij\n", 10) // 110 runes
	lineChunks := ChunkText(lines, 50)
	for i, c := range lineChunks {
		if len([]rune(c)) > 50 {
			t.Errorf("chunk[%d] exceeds 50 runes: %d", i, len([]rune(c)))
		}
	}
	if strings.Join(lineChunks, "") != lines {
		t.Errorf("rejoined newline chunks do not match original")
	}
}

func TestRunnerWorkdirLockAndANSIStrip(t *testing.T) {
	t.Setenv("BOT_AGY_TEST_HELPER", "1")
	ws := t.TempDir()

	r := New(os.Args[0], []string{"-test.run=TestHelperProcess", "--", "echo"}, ws, 10*time.Second)
	res, err := r.Run(context.Background(), "hello bot-agy")
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("ExitCode = %d, want 0", res.ExitCode)
	}
	if strings.Contains(res.Output, "\x1b[") {
		t.Errorf("ANSI sequence was not stripped: %q", res.Output)
	}
	if !strings.Contains(res.Output, "PROMPT=hello bot-agy") {
		t.Errorf("missing prompt in output: %q", res.Output)
	}
	if !strings.Contains(strings.ToLower(res.Output), strings.ToLower(ws)) {
		t.Errorf("working directory not locked to %q, output=%q", ws, res.Output)
	}
}

func TestRunnerMutexAndCancel(t *testing.T) {
	t.Setenv("BOT_AGY_TEST_HELPER", "1")
	ws := t.TempDir()

	r := New(os.Args[0], []string{"-test.run=TestHelperProcess", "--", "sleep"}, ws, 30*time.Second)

	done := make(chan Result, 1)
	go func() {
		res, _ := r.Run(context.Background(), "long task")
		done <- res
	}()

	// Wait until runner reports running
	deadline := time.Now().Add(3 * time.Second)
	for !r.Status().Running && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !r.Status().Running {
		t.Fatal("runner did not enter running state")
	}

	// Second concurrent call must immediately fail with ErrBusy
	if _, err := r.Run(context.Background(), "second task"); !errors.Is(err, ErrBusy) {
		t.Fatalf("concurrent Run err = %v, want ErrBusy", err)
	}

	// Cancel must stop the sleeping process promptly
	if !r.Cancel() {
		t.Fatal("Cancel() returned false while task was running")
	}

	select {
	case res := <-done:
		if !res.Cancelled {
			t.Errorf("expected res.Cancelled=true, got false (exit=%d)", res.ExitCode)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled task did not terminate within 5s")
	}
}
