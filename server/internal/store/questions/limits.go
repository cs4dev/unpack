package questions

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Limit adds to one of today's counts, which may not pass Most.
type Limit struct {
	Name string // visitor, address or spend
	Who  string
	Add  int64
	Most int64
}

// LimitError says which limit was reached.
type LimitError struct{ Name string }

func (e LimitError) Error() string { return "daily limit reached: " + e.Name }

// Take adds all limits to today's counts, or none of them when one would be passed. It returns
// the day they were added to. Always give limits in the same order, so that two questions never
// wait for each other.
func (s *Store) Take(ctx context.Context, limits ...Limit) (day string, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT (now() AT TIME ZONE 'Asia/Singapore')::date::text").Scan(&day); err != nil {
			return err
		}
		// hard-delete: SPEC §4.8, counts are for one day
		if _, err := tx.Exec(ctx, "DELETE FROM "+s.dailyCounts+" WHERE day < $1", day); err != nil {
			return err
		}
		for _, l := range limits {
			if l.Add > l.Most {
				return LimitError{l.Name}
			}
			done, err := tx.Exec(ctx, "INSERT INTO "+s.dailyCounts+" AS c (day, name, who, amount) VALUES ($1, $2, $3, $4) "+
				"ON CONFLICT (day, name, who) DO UPDATE SET amount = c.amount + $4 WHERE c.amount + $4 <= $5",
				day, l.Name, l.Who, l.Add, l.Most)
			if err != nil {
				return err
			}
			if done.RowsAffected() == 0 {
				return LimitError{l.Name}
			}
		}
		return nil
	})
	if limit := (LimitError{}); err != nil && !errors.As(err, &limit) {
		return "", fmt.Errorf("count towards the limits: %w", err)
	}
	return day, err
}

// GiveBack takes Add off a day's count again. A count that was reset in between stays at zero.
func (s *Store) GiveBack(ctx context.Context, day string, l Limit) error {
	if _, err := s.db.Exec(ctx, "UPDATE "+s.dailyCounts+" SET amount = greatest(amount - $4, 0) WHERE day = $1 AND name = $2 AND who = $3",
		day, l.Name, l.Who, l.Add); err != nil {
		return fmt.Errorf("correct the limits: %w", err)
	}
	return nil
}
