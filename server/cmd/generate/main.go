// Command generate makes the sample data and loads it into the database.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"unpack/internal/config"
	"unpack/internal/sample"
	"unpack/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("sample data not loaded", "error", err)
		os.Exit(1)
	}
}

func run() error {
	name := flag.String("set", "small", "small or full")
	ifMissing := flag.Bool("if-missing", false, "keep a loaded set of either size, unless it is out of date")
	key := flag.String("key", "", "only write the answer key to this file")
	flag.Parse()

	set, err := sample.New(*name)
	if err != nil {
		return err
	}
	if *key != "" {
		out, err := json.MarshalIndent(set.AnswerKey(), "", "  ")
		if err != nil {
			return fmt.Errorf("write answer key: %w", err)
		}
		return os.WriteFile(*key, append(out, '\n'), 0o644)
	}

	url, err := config.DatabaseURL()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	reader, err := config.ReaderURL()
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}
	if err := store.SetReader(ctx, db, reader); err != nil {
		return err
	}
	if *ifMissing {
		loaded, version, err := store.Loaded(ctx, db, store.Schema)
		if err != nil {
			return err
		}
		if loaded != "" && version == store.Version {
			slog.Info("sample data is up to date", "set", loaded)
			return nil
		}
		if loaded != "" && loaded != set.Name { // out of date: replace it with the same size
			if set, err = sample.New(loaded); err != nil {
				return err
			}
		}
	}
	start := time.Now()
	if err := store.Load(ctx, db, set, store.Schema); err != nil {
		return err
	}
	slog.Info("sample data loaded", "set", set.Name, "took", time.Since(start).Round(time.Second).String())
	return nil
}
