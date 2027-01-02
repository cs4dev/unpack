package questions

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// What a Use counts.
const (
	Typed  = "typed"
	Picked = "picked"
	Why    = "why"
	Visit  = "visit"
	Voted  = "vote"
	Cost   = "cost" // in billionths of a US dollar
)

// Use is a total for one day.
type Use struct {
	Day                  time.Time // at midnight UTC
	What, Outcome, About string
	Amount               int64
}

// Outcomes of a visit and a vote.
const (
	New   = "new"
	Back  = "back"
	Right = "right"
	Wrong = "wrong"
)

const (
	addUp      = " ON CONFLICT (day, what, outcome, about) DO UPDATE SET amount = u.amount + excluded.amount"
	visitTotal = "day, 'visit' AS what, CASE WHEN back THEN 'back' ELSE 'new' END AS outcome, count(*) AS amount"
	voteTotal  = "(voted_at AT TIME ZONE 'Asia/Singapore')::date AS day, 'vote' AS what, CASE WHEN yes THEN 'right' ELSE 'wrong' END AS outcome, count(*) AS amount"
)

// Visit notes that a browser was here today. Only the first time in a day counts.
func (s *Store) Visit(ctx context.Context, visitor string) error {
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.visits+" (day, visitor, back) "+
		"SELECT today, $1, EXISTS (SELECT FROM "+s.visits+" WHERE visitor = $1 AND day >= today - 30 AND day < today) "+
		"FROM (SELECT (now() AT TIME ZONE 'Asia/Singapore')::date AS today) AS d ON CONFLICT DO NOTHING", visitor); err != nil {
		return fmt.Errorf("count a visit: %w", err)
	}
	return nil
}

// Count adds one to today's total of what.
func (s *Store) Count(ctx context.Context, what, outcome, about string) error {
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.usage+" AS u (day, what, outcome, about, amount) "+
		"VALUES ((now() AT TIME ZONE 'Asia/Singapore')::date, $1, $2, $3, 1)"+addUp, what, outcome, about); err != nil {
		return fmt.Errorf("count a question: %w", err)
	}
	return nil
}

// Usage returns all totals and the day it is in Singapore.
func (s *Store) Usage(ctx context.Context) (today time.Time, uses []Use, err error) {
	if err := s.db.QueryRow(ctx, "SELECT (now() AT TIME ZONE 'Asia/Singapore')::date").Scan(&today); err != nil {
		return today, nil, fmt.Errorf("read the usage: %w", err)
	}
	// ponytail: reads every day there is, some thousand rows a year. Ask for the last 12 weeks if that gets slow.
	rows, _ := s.db.Query(ctx, "SELECT day, what, outcome, about, amount FROM "+s.usage+ // the error comes back from CollectRows
		" UNION ALL SELECT day, what, outcome, '', amount FROM (SELECT "+visitTotal+" FROM "+s.visits+" GROUP BY day, back) AS v"+
		" UNION ALL SELECT day, what, outcome, '', amount FROM (SELECT "+voteTotal+" FROM "+s.votes+" GROUP BY 1, yes) AS w"+
		" UNION ALL SELECT (called_at AT TIME ZONE 'Asia/Singapore')::date, 'cost', '', '', sum(cost_nanousd)::bigint FROM "+s.aiCalls+" GROUP BY 1")
	uses, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Use])
	if err != nil {
		return today, nil, fmt.Errorf("read the usage: %w", err)
	}
	return today, uses, nil
}

// forget deletes visits and votes from before a time after adding them to the totals, and returns
// how many votes that was.
func (s *Store) forget(ctx context.Context, tx pgx.Tx, before time.Time) (votes int64, err error) {
	total := ", kept AS (INSERT INTO " + s.usage + " AS u (day, what, outcome, amount) SELECT "
	if err := tx.QueryRow(ctx, "WITH gone AS ("+
		// hard-delete: SPEC §6, votes and comments are kept for 30 days
		"DELETE FROM "+s.votes+" WHERE voted_at < $1 RETURNING voted_at, yes)"+
		total+voteTotal+" FROM gone GROUP BY 1, yes"+addUp+") SELECT count(*) FROM gone", before).Scan(&votes); err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, "WITH gone AS ("+
		// hard-delete: SPEC §6, ids of browsers are kept for 30 days
		"DELETE FROM "+s.visits+" WHERE day < ($1::timestamptz AT TIME ZONE 'Asia/Singapore')::date RETURNING day, back)"+
		total+visitTotal+" FROM gone GROUP BY day, back"+addUp+") SELECT count(*) FROM gone", before)
	return votes, err
}
