package store

import (
	"context"
	"fmt"
	"net/url"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Reader is the database user behind every answer. It can only read the sample data.
const Reader = "unpack_reader"

// SetReader creates the user, or brings it up to date, with the password in readerURL.
func SetReader(ctx context.Context, db *pgxpool.Pool, readerURL string) error {
	u, err := url.Parse(readerURL)
	if err != nil {
		return fmt.Errorf("read the reader's settings: %w", err)
	}
	password, _ := u.User.Password()
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("set up %s: %w", Reader, err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // does nothing after a commit
	// Users are shared by the whole database, so only one program may change them at a time.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('unpack_reader'))"); err != nil {
		return fmt.Errorf("lock %s: %w", Reader, err)
	}
	// A password cannot be a parameter here, so Postgres quotes it.
	var alter string
	if err := tx.QueryRow(ctx, "SELECT format('ALTER ROLE unpack_reader LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD %L', $1::text)", password).Scan(&alter); err != nil {
		return fmt.Errorf("set up %s: %w", Reader, err)
	}
	for _, sql := range []string{
		"DO $$ BEGIN CREATE ROLE unpack_reader; EXCEPTION WHEN duplicate_object THEN NULL; END $$",
		"ALTER ROLE unpack_reader SET default_transaction_read_only = on",
		"ALTER ROLE unpack_reader SET statement_timeout = '5s'",
		// For questions about months of orders: sort in memory, on all four of the server's processors.
		"ALTER ROLE unpack_reader SET work_mem = '64MB'",
		"ALTER ROLE unpack_reader SET max_parallel_workers_per_gather = 4",
		// A plan made for a week is slow for half a year, so each query is planned for its own dates.
		"ALTER ROLE unpack_reader SET plan_cache_mode = force_custom_plan",
		"ALTER ROLE unpack_reader SET search_path = " + Schema,
		"REVOKE TEMPORARY ON DATABASE unpack FROM PUBLIC",
		alter,
	} {
		if _, err := tx.Exec(ctx, sql); err != nil {
			return fmt.Errorf("set up %s: %w", Reader, err)
		}
	}
	return tx.Commit(ctx)
}
