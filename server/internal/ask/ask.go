// Package ask turns a question into a result: an answer, a question back or a refusal.
package ask

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"unpack/internal/answer"
	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/store/questions"
	"unpack/internal/trace"
	"unpack/internal/why"
)

// MaxLength is how many characters a question may have (SPEC §5).
const MaxLength = 300

var (
	// ErrQuestion means the question is empty or too long.
	ErrQuestion = errors.New("a question needs 1 to 300 characters")
	// ErrUnavailable means the AI gave no usable plan.
	ErrUnavailable = errors.New("the AI service is unavailable")
	// ErrChoice means the choice was not offered.
	ErrChoice = errors.New("that choice was not offered")
	// ErrLimit means the visitor, or everyone together, has used up today's questions.
	ErrLimit = errors.New("no more questions today")
	// ErrNotFound means there is no such question.
	ErrNotFound = questions.ErrNotFound
)

// Kind is what a question led to.
type Kind string

const (
	Answered Kind = "answer"
	Clarify  Kind = "clarify"
	Refused  Kind = "refuse"
)

// Result is everything a screen needs.
type Result struct {
	ID          string         `json:"id"`
	Question    string         `json:"question"`
	Kind        Kind           `json:"kind"`
	Understood  answer.Line    `json:"understood,omitempty"`
	Answer      *answer.Answer `json:"answer,omitempty"`
	Choices     []Choice       `json:"choices,omitempty"`
	Chosen      *Chosen        `json:"chosen,omitempty"`
	Reason      string         `json:"reason,omitempty"`
	Suggestions []Suggestion   `json:"suggestions,omitempty"`
	// Why is true when Service.Why can look for the reason behind the change.
	Why bool `json:"why,omitempty"`
}

// Choice is one meaning of an unclear word.
type Choice struct {
	ID   metrics.ID `json:"id"`
	Name string     `json:"name"`
	Text string     `json:"text"`
}

// Chosen says which meaning an answer uses, and where to change it.
type Chosen struct {
	Name string `json:"name"`
	From string `json:"from"`
}

// Suggestion is a question that can be answered.
type Suggestion struct {
	ID       string `json:"id"`
	Question string `json:"question"`
}

// Step is a part of the work that is done. Understood comes first and says how the question was read.
type Step struct {
	Step       answer.Step `json:"step"`
	Understood answer.Line `json:"understood,omitempty"`
}

const stepUnderstood answer.Step = "understood"

// Service answers questions.
type Service struct {
	DB      why.DB
	Store   *questions.Store
	Planner *Planner
	// Voted tells Housekeep that there is a vote to send. It needs room for one.
	Voted chan struct{}
}

//go:embed saved.json
var savedJSON []byte

type savedQuestion struct {
	ID       string          `json:"id"`
	Question string          `json:"question"`
	Plan     json.RawMessage `json:"plan"`
}

// saved are the example questions. They use no AI, cost nothing and are not stored (SPEC §4.8).
var saved = mustRead(savedJSON)

func mustRead(raw []byte) []questions.Question {
	var list []savedQuestion
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil // TestSavedQuestions fails
	}
	return parsed(list)
}

func parsed(list []savedQuestion) []questions.Question {
	var err error
	out := make([]questions.Question, len(list))
	for i, q := range list {
		var p plan.Plan
		if err == nil {
			p, err = plan.Parse(q.Plan)
		}
		out[i] = questions.Question{ID: q.ID, Question: q.Question, Plan: p}
	}
	if err != nil {
		return nil // TestSavedQuestions and TestMap fail
	}
	return out
}

func findSaved(match func(questions.Question) bool) (questions.Question, bool) {
	for _, list := range [][]questions.Question{saved, onMap} {
		for _, q := range list {
			if match(q) {
				return q, true
			}
		}
	}
	return questions.Question{}, false
}

// Ask answers a question. step hears about progress.
func (s *Service) Ask(ctx context.Context, from Visitor, text string, step func(Step)) (r *Result, err error) {
	text = tidy(text)
	if text == "" || utf8.RuneCountInString(text) > MaxLength {
		return nil, ErrQuestion
	}
	ctx, span := trace.Start(ctx, trace.Chain, "question", text)
	defer func() { s.endTrace(ctx, span, r, err) }()
	if q, ok := findSaved(func(q questions.Question) bool { return strings.EqualFold(q.Question, text) }); ok {
		return s.finish(ctx, q, step)
	}
	settle, err := s.reserve(ctx, from, tries, maxTryNanoUSD)
	if err != nil {
		return nil, err
	}
	p, calls, err := s.Planner.Plan(ctx, text)
	if err = errors.Join(err, settle(calls)); err != nil {
		return nil, err
	}
	q := questions.Question{ID: rand.Text(), Question: text, Plan: askBack(text, p)}
	return s.keep(ctx, q, step)
}

// Try does what Ask does with a typed question, and returns the plan and the AI calls too. It uses
// no saved example, counts towards no limit and stores nothing. Only the evals use it.
func (s *Service) Try(ctx context.Context, text string) (*Result, plan.Plan, []questions.Call, error) {
	p, calls, err := s.Planner.Plan(ctx, text)
	if err != nil {
		return nil, p, calls, err
	}
	p = askBack(text, p)
	r, err := s.finish(ctx, questions.Question{Question: text, Plan: p}, nil)
	return r, p, calls, err
}

// Choose continues a question that was asked back.
func (s *Service) Choose(ctx context.Context, id string, metric metrics.ID, step func(Step)) (r *Result, err error) {
	ctx, span := trace.Start(ctx, trace.Chain, "choice", map[string]string{"question": id, "choice": string(metric)})
	defer func() { s.endTrace(ctx, span, r, err) }()
	q, isSaved, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	p, err := q.Plan.Choose(metric)
	if err != nil {
		return nil, ErrChoice
	}
	q.ID, q.Plan, q.Answer = q.ID+chosenMark+string(metric), p, nil
	if isSaved {
		return s.finish(ctx, q, step)
	}
	if done, err := s.Store.Get(ctx, q.ID); err == nil {
		return result(done), nil
	}
	return s.keep(ctx, q, step)
}

// Get finds an earlier result.
func (s *Service) Get(ctx context.Context, id string) (*Result, error) {
	q, isSaved, err := s.find(ctx, id)
	if err != nil {
		return nil, err
	}
	if isSaved {
		return s.finish(ctx, q, nil)
	}
	return result(q), nil
}

// chosenMark joins a question's id and the choice made.
const chosenMark = "~"

func (s *Service) find(ctx context.Context, id string) (q questions.Question, isSaved bool, err error) {
	base, choice, chosen := strings.Cut(id, chosenMark)
	if q, ok := findSaved(func(q questions.Question) bool { return q.ID == base }); ok {
		if !chosen {
			return q, true, nil
		}
		if q.Plan, err = q.Plan.Choose(metrics.ID(choice)); err != nil {
			return q, true, ErrNotFound
		}
		q.ID = id
		return q, true, nil
	}
	if !utf8.ValidString(id) || strings.ContainsRune(id, 0) { // Postgres refuses these with an error
		return q, false, ErrNotFound
	}
	q, err = s.Store.Get(ctx, id)
	return q, false, err
}

// finish measures what the plan asks for.
func (s *Service) finish(ctx context.Context, q questions.Question, step func(Step)) (*Result, error) {
	if q.Plan.Kind == plan.Lookup || q.Plan.Kind == plan.Explain {
		if step == nil {
			step = func(Step) {}
		}
		step(Step{stepUnderstood, answer.Understood(q.Plan)})
		a, err := s.measure(ctx, q.Plan, step)
		if err != nil {
			return nil, fmt.Errorf("answer question: %w", err)
		}
		q.Answer = a
	}
	return result(q), nil
}

func (s *Service) measure(ctx context.Context, p plan.Plan, step func(Step)) (*answer.Answer, error) {
	ctx, span := trace.Start(ctx, trace.Work, "answer", p)
	a, err := answer.Answerer{DB: s.DB, Step: func(done answer.Step) { step(Step{Step: done}) }}.Answer(ctx, p)
	if err != nil {
		span.End(nil, trace.Error, err.Error())
		return nil, err
	}
	out := map[string]any{"status": a.Status, "headline": plain(a.Headline), "checks_passed": a.Passed, "cause": a.Cause, "named": a.Named}
	if a.Status == answer.Held {
		span.End(out, trace.Warning, "held back: "+plain(a.Headline))
		return a, nil
	}
	span.End(out, trace.Normal, "")
	return a, nil
}

func (s *Service) keep(ctx context.Context, q questions.Question, step func(Step)) (*Result, error) {
	r, err := s.finish(ctx, q, step)
	if err != nil {
		return nil, err
	}
	q.Answer = r.Answer
	return r, s.Store.Save(ctx, q)
}

func result(q questions.Question) *Result {
	r := &Result{ID: q.ID, Question: q.Question, Kind: Answered, Understood: answer.Understood(q.Plan), Answer: q.Answer, Why: why.Offered(q.Answer)}
	switch q.Plan.Kind {
	case plan.Clarify:
		r.Kind = Clarify
		for _, id := range plan.GMVs {
			d, _ := metrics.Get(id)
			r.Choices = append(r.Choices, Choice{id, d.Name, d.Counts + ". " + d.Owner + " reports this one."})
		}
	case plan.Refuse:
		r.Kind, r.Reason = Refused, refusals[q.Plan.Reason]
		for _, q := range saved[:2] {
			r.Suggestions = append(r.Suggestions, Suggestion{q.ID, q.Question})
		}
	}
	if from, metric, ok := strings.Cut(q.ID, chosenMark); ok {
		d, _ := metrics.Get(metrics.ID(metric))
		r.Chosen = &Chosen{strings.ToLower(d.Name[:1]) + d.Name[1:], from}
	}
	return r
}

var refusals = map[plan.Reason]string{
	plan.OtherPlatform: "Unpack only has orders placed on this platform. It has nothing about other apps, so any answer would be a guess.",
	plan.NotInData:     "Unpack has orders, item values, vouchers, delivery times, opening hours and stock. It has nothing about what you asked, so any answer would be a guess.",
	plan.OutsideDates:  "The data covers 1 Jun to 29 Nov 2026. Unpack has nothing outside those dates and makes no forecasts.",
	plan.Unsupported:   "Unpack answers about one district, or about all of them together. It cannot rank districts, or answer about a single restaurant or shop.",
	plan.OffTopic:      "Unpack only answers questions about the food and grocery delivery orders in its sample data.",
}

var (
	gmv      = regexp.MustCompile(`(?i)\bgmv\b`)
	whichGMV = regexp.MustCompile(`(?i)\b(net|gross)\b`)
)

// askBack makes sure "GMV" alone is never guessed, whatever the AI chose (SPEC §4.7).
func askBack(text string, p plan.Plan) plan.Plan {
	if (p.Metric == metrics.NetGMV || p.Metric == metrics.GrossGMV) && gmv.MatchString(text) && !whichGMV.MatchString(text) {
		p.Kind, p.Then, p.Metric = plan.Clarify, p.Kind, ""
	}
	return p
}

// tidy turns any run of spaces, line breaks and unprintable characters into one space.
func tidy(text string) string {
	return strings.Join(strings.FieldsFunc(strings.ToValidUTF8(text, " "), func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
}
