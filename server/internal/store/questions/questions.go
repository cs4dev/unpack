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
	"unpack/internal/why"
)

// Schema is where the app keeps them.
const Schema = "app"

//go:embed schema.sql
var schemaSQL string

// Store reads and writes them.
type Store struct {
	db                                                                     *pgxpool.Pool
	questions, aiCalls, dailyCounts, traces, votes, reasons, usage, visits string // table names, quoted
}

// Question is one question with its result. Answer is nil when there is none to give.
type Question struct {
	ID       string
	Question string
	Plan     plan.Plan
	Answer   *answer.Answer
	After    string // the id of the question before, for a follow-up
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
	return &Store{db, table("questions"), table("ai_calls"), table("daily_counts"), table("traces"), table("votes"), table("reasons"), table("usage"), table("visits")}, nil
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
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.questions+" (id, question, plan, answer, after) VALUES ($1, $2, $3, $4, nullif($5, '')) ON CONFLICT (id) DO NOTHING",
		q.ID, q.Question, p, a, q.After); err != nil {
		return fmt.Errorf("save question: %w", err)
	}
	return nil
}

// Get finds a question, or returns ErrNotFound.
func (s *Store) Get(ctx context.Context, id string) (Question, error) {
	q := Question{ID: id}
	var p, a []byte
	err := s.db.QueryRow(ctx, "SELECT question, plan, answer, coalesce(after, '') FROM "+s.questions+" WHERE id = $1", id).Scan(&q.Question, &p, &a, &q.After)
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

// SaveReason keeps the reason found for an answer. The first one stays.
func (s *Store) SaveReason(ctx context.Context, answer string, r *why.Reason) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("save reason: %w", err)
	}
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.reasons+" (answer_id, reason) VALUES ($1, $2) ON CONFLICT (answer_id) DO NOTHING", answer, raw); err != nil {
		return fmt.Errorf("save reason: %w", err)
	}
	return nil
}

// Reason finds the reason of an answer, or returns ErrNotFound.
func (s *Store) Reason(ctx context.Context, answer string) (*why.Reason, error) {
	var raw []byte
	err := s.db.QueryRow(ctx, "SELECT reason FROM "+s.reasons+" WHERE answer_id = $1", answer).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	var r *why.Reason
	if err == nil {
		err = json.Unmarshal(raw, &r)
	}
	if err != nil {
		return nil, fmt.Errorf("read reason: %w", err)
	}
	return r, nil
}

// Record keeps the cost of a call.
func (s *Store) Record(ctx context.Context, c Call) error {
	if _, err := s.db.Exec(ctx, "INSERT INTO "+s.aiCalls+" (model, outcome, input_tokens, output_tokens, cost_nanousd) VALUES ($1, $2, $3, $4, $5)",
		c.Model, c.Outcome, c.InputTokens, c.OutputTokens, c.CostNanoUSD); err != nil {
		return fmt.Errorf("record AI call: %w", err)
	}
	return nil
}
