// Package store holds the sample data's tables and fills them.
package store

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"unpack/internal/metrics"
	"unpack/internal/sample"
)

// Schema is where the app reads the sample data.
const Schema = "sample"

//go:embed schema.sql
var schemaSQL string

//go:embed indexes.sql
var indexesSQL string

// Version names the rows, the tables and the views. A loaded set with another version is out of date.
var Version = fmt.Sprintf("%s-%.4x", sample.Fingerprint, sha256.Sum256([]byte(schemaSQL+indexesSQL+metrics.Views+metrics.Summary)))

// Loaded returns the set in schema and its version, or nothing when there is none.
func Loaded(ctx context.Context, db *pgxpool.Pool, schema string) (set, version string, err error) {
	err = db.QueryRow(ctx, "SELECT set_name, version FROM "+pgx.Identifier{schema, "build"}.Sanitize()).Scan(&set, &version)
	if missing := (*pgconn.PgError)(nil); errors.As(err, &missing) && missing.Code == "42P01" { // no such table
		return "", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("read which set is loaded: %w", err)
	}
	return set, version, nil
}

// Load fills a new schema, then puts it in place of the old one in a single step. If anything
// fails, the old data stays in use. Nothing outside the two schemas is touched. SetReader must
// have run before.
func Load(ctx context.Context, db *pgxpool.Pool, s *sample.Set, schema string) error {
	conn, err := db.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	// Closed rather than returned to the pool, which also drops its lock and settings.
	c := conn.Hijack()
	defer func() { _ = c.Close(context.WithoutCancel(ctx)) }()

	var free bool
	if err := c.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext($1))", "load "+schema).Scan(&free); err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	if !free {
		return errors.New("another load is running")
	}

	building := schema + "_new"
	newName, oldName := pgx.Identifier{building}.Sanitize(), pgx.Identifier{schema}.Sanitize()
	// Parallel index builds need more shared memory than a container has by default.
	if _, err := c.Exec(ctx, "DROP SCHEMA IF EXISTS "+newName+" CASCADE; CREATE SCHEMA "+newName+"; SET search_path TO "+newName+
		"; SET max_parallel_maintenance_workers = 0; SET max_parallel_workers_per_gather = 0; SET maintenance_work_mem = '256MB'; "+schemaSQL); err != nil {
		return fmt.Errorf("create tables: %w", err)
	}
	if err := fill(ctx, db, c, s, building); err != nil {
		return err
	}
	if _, err := c.Exec(ctx, indexesSQL); err != nil {
		return fmt.Errorf("check rows and add indexes: %w", err)
	}
	if _, err := c.Exec(ctx, metrics.Views); err != nil {
		return fmt.Errorf("create views: %w", err)
	}
	if _, err := c.Exec(ctx, metrics.Summary); err != nil {
		return fmt.Errorf("add up the orders for the map: %w", err)
	}
	if _, err := c.Exec(ctx, "GRANT USAGE ON SCHEMA "+newName+" TO "+Reader+"; GRANT SELECT ON ALL TABLES IN SCHEMA "+newName+" TO "+Reader); err != nil {
		return fmt.Errorf("let %s read: %w", Reader, err)
	}
	if _, err := c.Exec(ctx, "INSERT INTO build VALUES ($1, $2)", s.Name, Version); err != nil {
		return fmt.Errorf("record the set: %w", err)
	}
	if _, err := c.Exec(ctx, "ANALYZE build, districts, sellers, orders, hours_online, stock_checks, notes, orders_by_hour"); err != nil {
		return fmt.Errorf("collect statistics: %w", err)
	}
	// Statements sent together run as one transaction.
	if _, err := c.Exec(ctx, "DROP SCHEMA IF EXISTS "+oldName+" CASCADE; ALTER SCHEMA "+newName+" RENAME TO "+oldName); err != nil {
		return fmt.Errorf("swap in the new data: %w", err)
	}
	return nil
}

func fill(ctx context.Context, db *pgxpool.Pool, c *pgx.Conn, s *sample.Set, schema string) error {
	feeds, sellers, notes := s.Feeds(), s.Sellers(), s.Notes()
	if _, err := c.CopyFrom(ctx, pgx.Identifier{schema, "districts"}, []string{"name", "complete_until"},
		pgx.CopyFromSlice(len(feeds), func(i int) ([]any, error) { return []any{feeds[i].District, feeds[i].CompleteUntil}, nil })); err != nil {
		return fmt.Errorf("copy districts: %w", err)
	}
	if _, err := c.CopyFrom(ctx, pgx.Identifier{schema, "sellers"}, []string{"id", "name", "service", "district", "lat", "lon"},
		pgx.CopyFromSlice(len(sellers), func(i int) ([]any, error) {
			v := sellers[i]
			return []any{v.ID, v.Name, string(v.Service), v.District, float64(v.Lat) / 1e6, float64(v.Lon) / 1e6}, nil
		})); err != nil {
		return fmt.Errorf("copy sellers: %w", err)
	}
	if _, err := c.CopyFrom(ctx, pgx.Identifier{schema, "notes"}, []string{"id", "written_at", "source", "district", "sellers", "title", "body"},
		pgx.CopyFromSlice(len(notes), func(i int) ([]any, error) {
			n := notes[i]
			return []any{n.ID, n.At, string(n.Source), n.District, append([]string{}, n.Sellers...), n.Title, n.Body}, nil
		})); err != nil {
		return fmt.Errorf("copy notes: %w", err)
	}
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(4)
	for part := range s.Parts() {
		g.Go(func() error {
			return s.Make(part, func(chunk sample.Chunk) error { return copyChunk(ctx, db, schema, chunk) })
		})
	}
	return g.Wait()
}

func copyChunk(ctx context.Context, db *pgxpool.Pool, schema string, c sample.Chunk) error {
	if _, err := db.CopyFrom(ctx, pgx.Identifier{schema, "orders"},
		[]string{"id", "service", "seller_id", "district", "placed_at", "status", "item_cents", "voucher_cents", "refund_cents", "refunded_at", "delivery_minutes", "is_test"},
		pgx.CopyFromSlice(len(c.Orders), func(i int) ([]any, error) {
			o := c.Orders[i]
			status := "delivered"
			if o.Cancelled {
				status = "cancelled"
			}
			return []any{o.ID, string(o.Service), unlessZero(o.SellerID), o.District, o.PlacedAt, status,
				o.Item, o.Voucher, o.Refund, unlessZero(o.RefundedAt), unlessZero(o.Minutes), o.Test}, nil
		})); err != nil {
		return fmt.Errorf("copy orders: %w", err)
	}
	if _, err := db.CopyFrom(ctx, pgx.Identifier{schema, "hours_online"}, []string{"seller_id", "day", "minutes"},
		pgx.CopyFromSlice(len(c.Hours), func(i int) ([]any, error) {
			return []any{c.Hours[i].SellerID, c.Hours[i].Day, c.Hours[i].Minutes}, nil
		})); err != nil {
		return fmt.Errorf("copy hours online: %w", err)
	}
	if _, err := db.CopyFrom(ctx, pgx.Identifier{schema, "stock_checks"}, []string{"seller_id", "product", "day", "out_of_stock"},
		pgx.CopyFromSlice(len(c.Stock), func(i int) ([]any, error) {
			return []any{c.Stock[i].SellerID, c.Stock[i].Product, c.Stock[i].Day, c.Stock[i].OutOfStock}, nil
		})); err != nil {
		return fmt.Errorf("copy stock checks: %w", err)
	}
	return nil
}

// unlessZero turns a zero value into SQL's NULL.
func unlessZero[T comparable](v T) any {
	if v == *new(T) {
		return nil
	}
	return v
}
