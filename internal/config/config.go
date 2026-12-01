package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultCLICommand     = "agy"
	DefaultTimeoutSeconds = 900
)

// Config holds the runtime settings for bot-agy.
// Only a single AllowedChatID is permitted (fail-closed, single-user human-driven).
type Config struct {
	BotToken       string   `json:"bot_token"`
	AllowedChatID  int64    `json:"allowed_chat_id"`
	WorkspaceDir   string   `json:"workspace_dir"`
	CLICommand     string   `json:"cli_command"`
	CLIArgs        []string `json:"cli_args"`
	TimeoutSeconds int      `json:"timeout_seconds"`
}

// Timeout returns the configured per-task execution timeout.
func (c Config) Timeout() time.Duration {
	if c.TimeoutSeconds <= 0 {
		return time.Duration(DefaultTimeoutSeconds) * time.Second
	}
	return time.Duration(c.TimeoutSeconds) * time.Second
}

// Load reads, normalizes, and strictly validates a JSON configuration file.
// If BOT_AGY_TOKEN is set in the environment, it overrides bot_token from the file.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}

	if envToken := strings.TrimSpace(os.Getenv("BOT_AGY_TOKEN")); envToken != "" {
		cfg.BotToken = envToken
	}

	if err := cfg.NormalizeAndValidate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// NormalizeAndValidate applies safe defaults and enforces mandatory security invariants.
func (c *Config) NormalizeAndValidate() error {
	c.BotToken = strings.TrimSpace(c.BotToken)
	if c.BotToken == "" || c.BotToken == "REPLACE_WITH_YOUR_TELEGRAM_BOT_TOKEN" {
		return errors.New("bot_token is required (set in config.json or BOT_AGY_TOKEN)")
	}

	if c.AllowedChatID == 0 {
		return errors.New("allowed_chat_id must be set to a single non-zero Telegram chat ID")
	}

	c.WorkspaceDir = strings.TrimSpace(c.WorkspaceDir)
	if c.WorkspaceDir == "" {
		return errors.New("workspace_dir is required")
	}

	absDir, err := filepath.Abs(c.WorkspaceDir)
	if err != nil {
		return fmt.Errorf("resolve workspace_dir %q: %w", c.WorkspaceDir, err)
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return fmt.Errorf("workspace_dir %q not accessible: %w", absDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("workspace_dir %q is not a directory", absDir)
	}
	c.WorkspaceDir = absDir

	c.CLICommand = strings.TrimSpace(c.CLICommand)
	if c.CLICommand == "" {
		c.CLICommand = DefaultCLICommand
	}

	if len(c.CLIArgs) == 0 {
		c.CLIArgs = []string{"-p"}
	}

	if c.TimeoutSeconds <= 0 {
		c.TimeoutSeconds = DefaultTimeoutSeconds
	}

	return nil
}
