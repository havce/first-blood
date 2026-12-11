package config

import (
	"log/slog"
	"testing"
	"time"
)

func TestLoadSuccess(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET", "super-secret")
	t.Setenv("CTFD_BASE_URL", "https://ctf.example.com/")
	t.Setenv("CTFD_API_TOKEN", "ctfd_token_123")
	t.Setenv("DISCORD_WEBHOOK_URL", "https://discord.com/api/webhooks/1/abc")
	t.Setenv("LISTEN_ADDR", ":9090")
	t.Setenv("WEBHOOK_MAX_AGE", "10m")
	t.Setenv("DISCORD_USERNAME", "Blood Bot")
	t.Setenv("DISCORD_AVATAR_URL", "https://example.com/avatar.png")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.CTFdBaseURL != "https://ctf.example.com" {
		t.Fatalf("expected trailing slash trimmed, got %q", cfg.CTFdBaseURL)
	}
	if cfg.ListenAddr != ":9090" {
		t.Fatalf("unexpected ListenAddr: %q", cfg.ListenAddr)
	}
	if cfg.WebhookMaxAge != 10*time.Minute {
		t.Fatalf("unexpected WebhookMaxAge: %v", cfg.WebhookMaxAge)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("unexpected LogLevel: %v", cfg.LogLevel)
	}
}

func TestLoadMissingRequired(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET", "")
	t.Setenv("CTFD_BASE_URL", "")
	t.Setenv("CTFD_API_TOKEN", "")
	t.Setenv("DISCORD_WEBHOOK_URL", "")

	if _, err := Load(); err == nil {
		t.Fatal("expected error for missing required environment variables")
	}
}
