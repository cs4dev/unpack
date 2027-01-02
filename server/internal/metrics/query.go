package metrics

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Querier runs a query.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Period is a span of Singapore days, both included, written YYYY-MM-DD.
type Period struct{ Name, From, To string }

// Filter limits a measure. Empty fields mean everything.
type Filter struct {
	Service   Service
	Districts []string
	Sellers   []string
}

// Split is how a measure is divided into rows.
type Split string

const (
	Total     Split = ""
	BySeller  Split = "seller"
	ByService Split = "service"
	ByDay     Split = "day"
)

// Value is exact: a whole number over a whole number.
type Value struct{ Num, Den int64 }

// Row is one line of a result. Key is the seller, service or day, and is empty for a total and
// for orders that have no seller.
type Row struct {
	Period, Key string
	Value       Value
}

// Result is what a query returned, with the query as anyone can run it.
type Result struct {
	Metric Definition
	Rows   []Row
	SQL    string
}

// Measure asks the database for one metric.
func Measure(ctx context.Context, db Querier, id ID, f Filter, periods []Period, split Split) (Result, error) {
	d, ok := Get(id)
	if !ok {
		return Result{}, fmt.Errorf("unknown metric %q", id)
	}
	var args []any
	sql, err := build(d, f, periods, split, func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	})
	if err != nil {
		return Result{}, err
	}
	printed, err := build(d, f, periods, split, literal)
	if err != nil {
		return Result{}, err
	}
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return Result{}, fmt.Errorf("measure %s: %w", id, err)
	}
	read, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Row, error) { return readRow(r, d, split) })
	if err != nil {
		return Result{}, fmt.Errorf("measure %s: %w", id, err)
	}
	return Result{d, read, printed + ";"}, nil
}

// build writes the query. value turns a value into a parameter, or into text for the receipt.
func build(d Definition, f Filter, periods []Period, split Split, value func(any) string) (string, error) {
	// Orders are found by the time they were placed, which is what the index holds.
	kind, from, to := "timestamptz", "placed_at >= from_time", "placed_at < to_time"
	if d.source != "completed_orders" {
		kind, from, to = "date", "day >= from_time", "day < to_time"
	}
	var list []string
	var first, last string // the earliest start and the latest end, as the query has them
	for _, p := range periods {
		end, err := time.Parse(time.DateOnly, p.To)
		if err != nil {
			return "", fmt.Errorf("read period: %w", err)
		}
		until, midnight := end.AddDate(0, 0, 1).Format(time.DateOnly), ""
		if kind == "timestamptz" {
			midnight = " 00:00+08"
		}
		if start, stop := p.From+midnight, until+midnight; first == "" {
			first, last = start, stop
		} else {
			first, last = min(first, start), max(last, stop)
		}
		list = append(list, fmt.Sprintf("(%s, %s::%s, %s::%s)", value(p.Name), value(p.From+midnight), kind, value(until+midnight), kind))
	}
	var where []string
	// Postgres cannot tell from a join how few rows the periods cover, and would read every order.
	if kind == "timestamptz" && len(periods) > 0 {
		where = append(where, "placed_at >= "+value(first)+"::timestamptz", "placed_at < "+value(last)+"::timestamptz")
	}
	if f.Service != "" {
		where = append(where, "service = "+value(string(f.Service)))
	}
	if len(f.Districts) > 0 {
		where = append(where, "district = ANY("+value(f.Districts)+"::text[])")
	}
	if len(f.Sellers) > 0 {
		where = append(where, "seller = ANY("+value(f.Sellers)+"::text[])")
	}
	keys := "period"
	if split != Total {
		keys += ", " + string(split)
	}
	rows := "periods\nJOIN " + d.source + " ON " + from + " AND " + to
	if len(where) > 0 {
		rows += "\nWHERE " + strings.Join(where, "\n  AND ")
	}
	next := "\n"
	if d.median {
		next = ", "
	}
	return "WITH periods (period, from_time, to_time) AS (\n  VALUES " + strings.Join(list, ",\n         ") + "\n)" + next + d.query(keys, rows), nil
}

// literal writes a value into the query text. The text is for reading and repeating by hand;
// Unpack itself always sends values as parameters.
func literal(v any) string {
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	if list, ok := v.([]string); ok {
		var out []string
		for _, s := range list {
			out = append(out, quote(s))
		}
		return "ARRAY[" + strings.Join(out, ", ") + "]"
	}
	return quote(fmt.Sprint(v))
}

func readRow(r pgx.CollectableRow, d Definition, split Split) (Row, error) {
	columns, err := r.Values()
	if err != nil {
		return Row{}, err
	}
	var out Row
	out.Period, _ = columns[0].(string)
	columns = columns[1:]
	if split != Total {
		switch key := columns[0].(type) {
		case string:
			out.Key = key
		case time.Time:
			out.Key = key.Format(time.DateOnly)
		}
		columns = columns[1:]
	}
	switch v := columns[0].(type) {
	case int64:
		out.Value.Num = v
	case float64: // a median of whole minutes is a whole or a half
		return Row{out.Period, out.Key, Value{int64(math.Round(v * 2)), 2}}, nil
	case nil: // nothing to take a median of
		return out, nil
	default:
		return Row{}, fmt.Errorf("unexpected value %T", v)
	}
	switch d.Unit {
	case Dollars:
		out.Value.Den = 100
	case Hours:
		out.Value.Den = 60
	case Percent:
		whole, ok := columns[1].(int64)
		if !ok {
			return Row{}, fmt.Errorf("unexpected whole %T", columns[1])
		}
		out.Value.Den = whole
	default:
		out.Value.Den = 1
	}
	return out, nil
}

// Feed is the time up to which a district's data is complete.
type Feed struct {
	District      string
	CompleteUntil time.Time
}

// Feeds returns every district in the data.
func Feeds(ctx context.Context, db Querier) ([]Feed, error) {
	rows, err := db.Query(ctx, "SELECT name, complete_until FROM districts ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("read feed status: %w", err)
	}
	feeds, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Feed])
	if err != nil {
		return nil, fmt.Errorf("read feed status: %w", err)
	}
	return feeds, nil
}
