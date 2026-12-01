package config

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestLoadAndDefaults(t *testing.T) {
	dir := t.TempDir()
	ws := filepath.Join(dir, "workspace")
	if err := os.MkdirAll(ws, 0o700); err != nil {
		t.Fatal(err)
	}

	cfgPath := filepath.Join(dir, "config.json")
	content := `{
		"bot_token": "123456:TEST_TOKEN",
		"allowed_chat_id": 987654321,
		"workspace_dir": ` + quoteJSON(ws) + `
	}`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.CLICommand != DefaultCLICommand {
		t.Errorf("CLICommand = %q, want %q", cfg.CLICommand, DefaultCLICommand)
	}
	if len(cfg.CLIArgs) != 1 || cfg.CLIArgs[0] != "-p" {
		t.Errorf("CLIArgs = %v, want [-p]", cfg.CLIArgs)
	}
	if cfg.TimeoutSeconds != DefaultTimeoutSeconds {
		t.Errorf("TimeoutSeconds = %d, want %d", cfg.TimeoutSeconds, DefaultTimeoutSeconds)
	}
	if cfg.AllowedChatID != 987654321 {
		t.Errorf("AllowedChatID = %d, want 987654321", cfg.AllowedChatID)
	}
}

func TestValidationRejectsInvalidConfig(t *testing.T) {
	dir := t.TempDir()

	cases := []struct {
		name string
		cfg  Config
	}{
		{
			name: "missing token",
			cfg:  Config{AllowedChatID: 1, WorkspaceDir: dir},
		},
		{
			name: "placeholder token",
			cfg:  Config{BotToken: "REPLACE_WITH_YOUR_TELEGRAM_BOT_TOKEN", AllowedChatID: 1, WorkspaceDir: dir},
		},
		{
			name: "zero allowed_chat_id",
			cfg:  Config{BotToken: "tok", AllowedChatID: 0, WorkspaceDir: dir},
		},
		{
			name: "missing workspace_dir",
			cfg:  Config{BotToken: "tok", AllowedChatID: 1, WorkspaceDir: ""},
		},
		{
			name: "nonexistent workspace_dir",
			cfg:  Config{BotToken: "tok", AllowedChatID: 1, WorkspaceDir: filepath.Join(dir, "nope")},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.cfg
			if err := c.NormalizeAndValidate(); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}
}

func TestEnvTokenOverride(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	content := `{
		"bot_token": "",
		"allowed_chat_id": 42,
		"workspace_dir": ` + quoteJSON(dir) + `
	}`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("BOT_AGY_TOKEN", "env-token-value")
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.BotToken != "env-token-value" {
		t.Errorf("BotToken = %q, want env-token-value", cfg.BotToken)
	}
}

func quoteJSON(s string) string {
	return strconv.Quote(s)
}
