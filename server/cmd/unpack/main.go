// Command unpack serves the Unpack API and web app.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"unpack/internal/api"
	"unpack/internal/ask"
	"unpack/internal/config"
	"unpack/internal/store/questions"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	work := run
	if len(os.Args) == 2 && os.Args[1] == "hash-password" {
		work = hashPassword
	}
	if err := work(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

// hashPassword turns the password on standard input into the setting SITE_PASSWORD_HASH.
func hashPassword() error {
	password, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read the password: %w", err)
	}
	hash, err := api.HashPassword(string(password))
	if err != nil {
		return err
	}
	_, err = io.WriteString(os.Stdout, hash)
	return err
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	door, err := api.NewDoor(cfg.SitePassword, cfg.LimitsSecret)
	if err != nil {
		return err
	}
	if cfg.SitePassword == api.NoPassword {
		slog.Warn("SITE_PASSWORD_HASH is off: the site opens without a password")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	reader, err := pgxpool.New(ctx, cfg.ReaderURL)
	if err != nil {
		return fmt.Errorf("open database as the reading user: %w", err)
	}
	defer reader.Close()
	store, err := questions.Open(ctx, db, questions.Schema)
	if err != nil {
		return err
	}
	if cfg.AnthropicKey == "" {
		slog.Warn("ANTHROPIC_API_KEY is not set: only the example questions can be answered")
	}
	asker := &ask.Service{DB: reader, Store: store, Planner: ask.NewPlanner(cfg.AnthropicKey)}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.New(db, reader, asker, door, cfg.LimitsSecret, cfg.WebDir, cfg.Version),
		ReadHeaderTimeout: 5 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", cfg.Addr, "version", cfg.Version)
	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shut down: %w", err)
	}
	return nil
}
