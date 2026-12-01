package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/gofrs/flock"

	"bot-agy/internal/config"
	"bot-agy/internal/runner"
	"bot-agy/internal/telegram"
)

func main() {
	configPath := flag.String("config", defaultConfigPath(), "path to config.json")
	noTray := flag.Bool("no-tray", false, "disable Windows system tray icon")
	flag.Parse()

	// Prevent duplicate instances from polling the same Bot Token concurrently.
	lockPath := filepath.Join(os.TempDir(), "bot-agy.lock")
	fileLock := flock.New(lockPath)
	locked, err := fileLock.TryLock()
	if err != nil || !locked {
		fmt.Fprintln(os.Stderr, "Error: bot-agy is already running.")
		os.Exit(1)
	}
	defer func() { _ = fileLock.Unlock() }()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("[Config] %v", err)
	}

	cliRunner := runner.New(cfg.CLICommand, cfg.CLIArgs, cfg.WorkspaceDir, cfg.Timeout())
	bot := telegram.New(cfg.BotToken, cfg.AllowedChatID, cliRunner)

	if err := bot.Start(); err != nil {
		log.Fatalf("[Telegram] %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if !*noTray {
		startTray(stop)
		defer stopTray()
	}

	log.Printf("[bot-agy] Running (workspace=%s, cli=%s)", cfg.WorkspaceDir, cliRunner.CommandSummary())
	<-ctx.Done()

	log.Println("[bot-agy] Shutting down...")
	bot.Stop()
	log.Println("[bot-agy] Stopped.")
}

func defaultConfigPath() string {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "config.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "config.json"
}
