package questions

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Vote says whether an answer was right.
type Vote struct {
	ID, TraceID string
	Yes         bool
	Comment     string
	at          time.Time
}

// SetTrace remembers the last trace of a question.
func (s *Store) SetTrace(ctx context.Context, question, trace string) error {
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.traces+" (question_id, trace_id) VALUES ($1, $2) "+
		"ON CONFLICT (question_id) DO UPDATE SET trace_id = $2, traced_at = now()", question, trace); err != nil {
		return fmt.Errorf("remember trace: %w", err)
	}
	return nil
}

// Vote keeps a visitor's vote. It replaces their earlier one on the same answer.
func (s *Store) Vote(ctx context.Context, question, visitor string, yes bool, comment string) error {
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.votes+" (question_id, visitor, yes, comment) VALUES ($1, $2, $3, $4) "+
		"ON CONFLICT (question_id, visitor) DO UPDATE SET yes = $3, comment = $4, voted_at = now(), sent = false",
		question, visitor, yes, comment); err != nil {
		return fmt.Errorf("save vote: %w", err)
	}
	return nil
}

// Unsent returns votes that Langfuse does not have yet, where there is a trace to put them on.
func (s *Store) Unsent(ctx context.Context) ([]Vote, error) {
	rows, _ := s.db.Query(ctx, "SELECT v.id::text, t.trace_id, v.yes, v.comment, v.voted_at FROM "+s.votes+" v JOIN "+s.traces+" t USING (question_id) "+
		"WHERE NOT v.sent ORDER BY v.voted_at LIMIT 100") // the error comes back from CollectRows
	votes, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v Vote, err error) {
		return v, row.Scan(&v.ID, &v.TraceID, &v.Yes, &v.Comment, &v.at)
	})
	if err != nil {
		return nil, fmt.Errorf("find votes to send: %w", err)
	}
	return votes, nil
}

// Sent records that Langfuse has a vote, unless the visitor changed it meanwhile.
func (s *Store) Sent(ctx context.Context, v Vote) error {
	if _, err := s.db.Exec(ctx, "UPDATE "+s.votes+" SET sent = true WHERE id::text = $1 AND voted_at = $2", v.ID, v.at); err != nil {
		return fmt.Errorf("record sent vote: %w", err)
	}
	return nil
}

// DeleteBefore removes what visitors wrote before a time, and the ids of their browsers, and returns how many questions and votes that was.
func (s *Store) DeleteBefore(ctx context.Context, before time.Time) (deleted int64, err error) {
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, statement := range []string{
			// hard-delete: SPEC §6, questions are kept for 30 days
			"DELETE FROM " + s.questions + " WHERE asked_at < $1",
			// hard-delete: SPEC §6, reasons are kept for 30 days
			"DELETE FROM " + s.reasons + " WHERE found_at < $1",
		} {
			done, err := tx.Exec(ctx, statement, before)
			if err != nil {
				return err
			}
			deleted += done.RowsAffected()
		}
		votes, err := s.forget(ctx, tx, before)
		if err != nil {
			return err
		}
		deleted += votes
		// hard-delete: SPEC §6, the traces themselves are deleted in Langfuse
		_, err = tx.Exec(ctx, "DELETE FROM "+s.traces+" WHERE traced_at < $1", before)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("delete old questions: %w", err)
	}
	return deleted, nil
}
