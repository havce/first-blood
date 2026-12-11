package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"
)

type Config struct {
	ListenAddr        string
	WebhookSecret     string
	WebhookMaxAge     time.Duration
	CTFdBaseURL       string
	CTFdAPIToken      string
	DiscordWebhookURL string
	DiscordUsername   string
	DiscordAvatarURL  string
	LogLevel          slog.Level
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:        getEnvOrDefault("LISTEN_ADDR", ":8080"),
		WebhookSecret:     strings.TrimSpace(os.Getenv("WEBHOOK_SECRET")),
		CTFdBaseURL:       strings.TrimRight(strings.TrimSpace(os.Getenv("CTFD_BASE_URL")), "/"),
		CTFdAPIToken:      strings.TrimSpace(os.Getenv("CTFD_API_TOKEN")),
		DiscordWebhookURL: strings.TrimSpace(os.Getenv("DISCORD_WEBHOOK_URL")),
		DiscordUsername:   getEnvOrDefault("DISCORD_USERNAME", "First Blood"),
		DiscordAvatarURL:  strings.TrimSpace(os.Getenv("DISCORD_AVATAR_URL")),
	}

	maxAgeStr := getEnvOrDefault("WEBHOOK_MAX_AGE", "5m")
	maxAge, err := time.ParseDuration(maxAgeStr)
	if err != nil {
		return Config{}, fmt.Errorf("invalid WEBHOOK_MAX_AGE %q: %w", maxAgeStr, err)
	}
	if maxAge < 0 {
		return Config{}, errors.New("WEBHOOK_MAX_AGE must be >= 0")
	}
	cfg.WebhookMaxAge = maxAge

	level, err := parseLogLevel(getEnvOrDefault("LOG_LEVEL", "info"))
	if err != nil {
		return Config{}, err
	}
	cfg.LogLevel = level

	var missing []string
	if cfg.WebhookSecret == "" {
		missing = append(missing, "WEBHOOK_SECRET")
	}
	if cfg.CTFdBaseURL == "" {
		missing = append(missing, "CTFD_BASE_URL")
	}
	if cfg.CTFdAPIToken == "" {
		missing = append(missing, "CTFD_API_TOKEN")
	}
	if cfg.DiscordWebhookURL == "" {
		missing = append(missing, "DISCORD_WEBHOOK_URL")
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	return cfg, nil
}

func getEnvOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("invalid LOG_LEVEL %q", raw)
	}
}
