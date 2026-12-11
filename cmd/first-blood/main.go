package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/havce/first-blood/internal/config"
	"github.com/havce/first-blood/internal/ctfd"
	"github.com/havce/first-blood/internal/discord"
	"github.com/havce/first-blood/internal/server"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("configuration error", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))

	httpClient := &http.Client{Timeout: 10 * time.Second}
	ctfdClient := ctfd.NewClient(cfg.CTFdBaseURL, cfg.CTFdAPIToken, httpClient)
	discordClient := discord.NewClient(cfg.DiscordWebhookURL, cfg.DiscordUsername, cfg.DiscordAvatarURL, httpClient)

	handler := server.New(server.Options{
		WebhookSecret: cfg.WebhookSecret,
		WebhookMaxAge: cfg.WebhookMaxAge,
		CTFdBaseURL:   cfg.CTFdBaseURL,
		CTFdClient:    ctfdClient,
		DiscordClient: discordClient,
		Logger:        logger,
	})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting server", "addr", cfg.ListenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutting down server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}
	}
}
