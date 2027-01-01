// Package questions keeps what visitors ask and what the AI costs. It is apart from store, which
// contains the answer key and must stay out of the web server.
package questions

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"unpack/internal/answer"
	"unpack/internal/plan"
)

// Schema is where the app keeps them.
const Schema = "app"

//go:embed schema.sql
var schemaSQL string

// Store reads and writes them.
type Store struct {
	db                                             *pgxpool.Pool
	questions, aiCalls, dailyCounts, traces, votes string // table names, quoted
}

// Question is one question with its result. Answer is nil when there is none to give.
type Question struct {
	ID       string
	Question string
	Plan     plan.Plan
	Answer   *answer.Answer
}

// Call is one request to the AI.
type Call struct {
	Model                     string
	Outcome                   string // ok, rejected or failed
	InputTokens, OutputTokens int64
	CostNanoUSD               int64
	// Unknown means no reply came, so the AI service may still charge for the call.
	Unknown bool
}

// ErrNotFound means there is no such question.
var ErrNotFound = errors.New("no such question")

// Open creates the tables if they are missing.
func Open(ctx context.Context, db *pgxpool.Pool, schema string) (*Store, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("prepare %s: %w", schema, err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // does nothing after a commit
	name := pgx.Identifier{schema}.Sanitize()
	// Two programs starting together would otherwise both try to create them.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "prepare "+schema); err != nil {
		return nil, fmt.Errorf("prepare %s: %w", schema, err)
	}
	if _, err := tx.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS "+name+"; SET LOCAL search_path TO "+name+"; "+schemaSQL); err != nil {
		return nil, fmt.Errorf("prepare %s: %w", schema, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("prepare %s: %w", schema, err)
	}
	table := func(t string) string { return pgx.Identifier{schema, t}.Sanitize() }
	return &Store{db, table("questions"), table("ai_calls"), table("daily_counts"), table("traces"), table("votes")}, nil
}

// Save keeps a question. Saving the same id again changes nothing.
func (s *Store) Save(ctx context.Context, q Question) error {
	p, err := json.Marshal(q.Plan)
	if err != nil {
		return fmt.Errorf("save question: %w", err)
	}
	var a []byte // NULL without an answer
	if q.Answer != nil {
		if a, err = json.Marshal(q.Answer); err != nil {
			return fmt.Errorf("save question: %w", err)
		}
	}
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.questions+" (id, question, plan, answer) VALUES ($1, $2, $3, $4) ON CONFLICT (id) DO NOTHING",
		q.ID, q.Question, p, a); err != nil {
		return fmt.Errorf("save question: %w", err)
	}
	return nil
}

// Get finds a question, or returns ErrNotFound.
func (s *Store) Get(ctx context.Context, id string) (Question, error) {
	q := Question{ID: id}
	var p, a []byte
	err := s.db.QueryRow(ctx, "SELECT question, plan, answer FROM "+s.questions+" WHERE id = $1", id).Scan(&q.Question, &p, &a)
	if errors.Is(err, pgx.ErrNoRows) {
		return q, ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal(p, &q.Plan)
	}
	if err == nil && a != nil {
		err = json.Unmarshal(a, &q.Answer)
	}
	if err != nil {
		return q, fmt.Errorf("read question: %w", err)
	}
	return q, nil
}

// Record keeps the cost of a call.
func (s *Store) Record(ctx context.Context, c Call) error {
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.aiCalls+" (model, outcome, input_tokens, output_tokens, cost_nanousd) VALUES ($1, $2, $3, $4, $5)",
		c.Model, c.Outcome, c.InputTokens, c.OutputTokens, c.CostNanoUSD); err != nil {
		return fmt.Errorf("record AI call: %w", err)
	}
	return nil
}
