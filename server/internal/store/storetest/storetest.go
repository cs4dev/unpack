// Package storetest gives a test its own copy of the small sample set. Only tests may import it.
package storetest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"unpack/internal/config"
	"unpack/internal/sample"
	"unpack/internal/store"
	"unpack/internal/trace"
)

// Load fills schema and returns connections to it: one as the owner, one as the reading user.
// The schema is dropped when the test ends, so every package needs its own name.
func Load(t *testing.T, schema string) (owner, reader *pgxpool.Pool, set *sample.Set) {
	t.Helper()
	ctx := context.Background()
	open := func(read func() (string, error), tracer pgx.QueryTracer) (*pgxpool.Pool, string) {
		url, err := read()
		if err != nil {
			t.Fatalf("%v: run `bash scripts/init.sh`, then `set -a; . ./.env; set +a` in the project root", err)
		}
		cfg, err := pgxpool.ParseConfig(url)
		if err != nil {
			t.Fatal(err)
		}
		cfg.ConnConfig.RuntimeParams["search_path"] = schema
		cfg.ConnConfig.Tracer = tracer
		db, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		return db, url
	}
	owner, _ = open(config.DatabaseURL, nil)
	reader, url := open(config.ReaderURL, trace.Queries{}) // as in cmd/unpack
	if err := store.SetReader(ctx, owner, url); err != nil {
		t.Fatal(err)
	}
	drop := func() {
		for _, name := range []string{schema, schema + "_new"} {
			if _, err := owner.Exec(ctx, "DROP SCHEMA IF EXISTS "+pgx.Identifier{name}.Sanitize()+" CASCADE"); err != nil {
				t.Error(err)
			}
		}
	}
	drop()
	t.Cleanup(drop)
	set, err := sample.New("small")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Load(ctx, owner, set, schema); err != nil {
		t.Fatal(err)
	}
	return owner, reader, set
}
