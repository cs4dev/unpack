package ask

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"unpack/internal/plan"
	"unpack/internal/store/questions"
	"unpack/internal/trace"
	"unpack/internal/why"
)

const (
	whyEffort     = anthropic.OutputConfigEffortLow
	maxWhyInput   = 15000            // tokens; the last step of a search takes about 6,000
	whyCalls      = why.MaxSteps + 1 // one retry
	whyTime       = 35 * time.Second // for the whole search, less than the API waits
	maxWhyTryNano = maxWhyInput*inputNanoUSD + maxOutputTokens*outputNanoUSD
	whyMark       = chosenMark + "why" // ends the id of a reason, for votes and traces
)

//go:embed recorded.json
var recordedJSON []byte

// recorded are the steps that the AI chose for the example questions, by question id. They come
// from a real search (scripts/evals.sh -record); code runs them again each time.
var recorded = func() (out map[string][]why.Choice) {
	_ = json.Unmarshal(recordedJSON, &out) // TestWhy fails
	return out
}()

// recordedFor finds the steps for any question with the same plan as an example, such as the map's.
func recordedFor(p plan.Plan) ([]why.Choice, bool) {
	for _, q := range saved {
		if steps, ok := recorded[q.ID]; ok && reflect.DeepEqual(q.Plan, p) {
			return steps, true
		}
	}
	return nil, false
}

// replay gives recorded steps in turn.
type replay struct{ steps []why.Choice }

func (r *replay) Next(context.Context, string) (why.Choice, error) {
	if len(r.steps) == 0 {
		return why.Choice{}, why.ErrUnfinished
	}
	next := r.steps[0]
	r.steps = r.steps[1:]
	return next, nil
}

// Reason finds what an earlier search found, or ErrNotFound.
func (s *Service) Reason(ctx context.Context, id string) (*why.Reason, error) {
	r, _, err := s.reason(ctx, id, nil)
	return r, err
}

// reason returns what needs no AI. Without that it returns ErrNotFound, and the answer when there
// is one to search for.
func (s *Service) reason(ctx context.Context, id string, step func(why.Step)) (*why.Reason, *Result, error) {
	about, err := s.Get(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if !about.Why {
		return nil, nil, ErrNotFound
	}
	if steps, ok := recordedFor(about.Answer.Plan); ok {
		r, err := why.Find(ctx, s.DB, about.Answer, &replay{steps}, step)
		return r, about, err
	}
	r, err := s.Store.Reason(ctx, about.ID)
	return r, about, err
}

// Why looks for the reason behind an answer, once for everyone. step hears about progress.
func (s *Service) Why(ctx context.Context, from Visitor, id string, step func(why.Step)) (r *why.Reason, err error) {
	ctx, span := trace.Start(ctx, trace.Chain, "find out why", map[string]string{"answer": id})
	defer func() {
		s.endWhy(ctx, span, id, r, err)
		s.countWhy(ctx, from, r, err)
	}()
	r, about, err := s.reason(ctx, id, step)
	if about == nil || !errors.Is(err, ErrNotFound) {
		return r, err
	}
	settle, err := s.reserve(ctx, from, whyCalls, maxWhyTryNano)
	if err != nil {
		return nil, err
	}
	r, _, calls, err := s.search(ctx, about, step)
	if err = errors.Join(err, settle(calls)); err != nil {
		return nil, err
	}
	return r, s.Store.SaveReason(ctx, about.ID, r)
}

// TryWhy does what Why does, and returns the AI's choices and calls too. It counts towards no limit
// and stores nothing. Only the evals use it.
func (s *Service) TryWhy(ctx context.Context, p plan.Plan) (*why.Reason, []why.Choice, []questions.Call, error) {
	about, err := s.finish(ctx, questions.Question{Plan: p}, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	if !about.Why {
		return nil, nil, nil, ErrNotFound
	}
	return s.search(ctx, about, nil)
}

func (s *Service) search(ctx context.Context, about *Result, step func(why.Step)) (*why.Reason, []why.Choice, []questions.Call, error) {
	limited, cancel := context.WithTimeout(ctx, whyTime)
	defer cancel()
	ai := &searcher{planner: s.Planner, spare: whyCalls - why.MaxSteps}
	r, err := why.Find(limited, s.DB, about.Answer, ai, step)
	if errors.Is(err, why.ErrUnfinished) || limited.Err() != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "a search ended without a report", "error", err)
		err = ErrUnavailable
	}
	return r, ai.choices, ai.calls, err
}

func (s *Service) endWhy(ctx context.Context, span trace.Span, id string, r *why.Reason, err error) {
	switch {
	case ctx.Err() != nil:
		span.End(nil, trace.Warning, "the visitor left, or it took too long")
		return
	case errors.Is(err, ErrLimit), errors.Is(err, ErrNotFound):
		span.End(nil, trace.Warning, err.Error())
		return
	case err != nil:
		span.End(nil, trace.Error, err.Error())
		return
	}
	span.Note("question_id", id)
	span.Note("steps", len(r.Steps))
	reasons := map[string]string{}
	for _, v := range r.Sellers {
		reasons[v.Name] = v.Title
	}
	span.End(map[string]any{"question": r.Question, "headline": r.Headline, "reasons": reasons, "ruled_out": len(r.RuledOut)}, trace.Normal, "")
	if trace := span.TraceID(); trace != "" {
		if err := s.Store.SetTrace(ctx, id+whyMark, trace); err != nil {
			slog.WarnContext(ctx, "a vote cannot reach its trace", "error", err)
		}
	}
}

// searcher is the AI behind one search. It remembers the conversation.
type searcher struct {
	planner  *Planner
	messages []anthropic.MessageParam
	tool     string // the id of the last choice, which the next message answers
	spare    int    // failed calls that may still be repeated
	calls    []questions.Call
	choices  []why.Choice
}

// Next sends what came of the last choice and returns the next one.
func (a *searcher) Next(ctx context.Context, said string) (why.Choice, error) {
	if a.planner == nil || a.planner.client == nil {
		return why.Choice{}, ErrUnavailable
	}
	block := anthropic.NewTextBlock(said)
	if a.tool != "" {
		block = anthropic.NewToolResultBlock(a.tool, said, false)
	}
	a.messages = append(a.messages, anthropic.NewUserMessage(block))
	for {
		choice, err := a.try(ctx, said)
		if err == nil {
			a.choices = append(a.choices, choice)
			return choice, nil
		}
		if ctx.Err() != nil {
			return why.Choice{}, ctx.Err()
		}
		slog.WarnContext(ctx, "no step from the AI", "error", err)
		if a.spare == 0 {
			return why.Choice{}, ErrUnavailable
		}
		a.spare--
	}
}

var whyTools = func() (out []anthropic.ToolUnionParam) {
	for _, t := range why.Tools {
		out = append(out, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{Name: t.Name, Description: anthropic.String(t.Description), Strict: anthropic.Bool(true),
			InputSchema: anthropic.ToolInputSchemaParam{Properties: t.Properties, Required: why.Keys(t.Properties), ExtraFields: map[string]any{"additionalProperties": false}}}})
	}
	return out
}()

func (a *searcher) try(ctx context.Context, said string) (got why.Choice, err error) {
	ctx, span := trace.Start(ctx, trace.Generation, "choose a step", said)
	call := questions.Call{Model: Model, Outcome: "failed"}
	defer func() {
		a.calls = append(a.calls, call)
		span.Cost(call.Model, call.InputTokens, call.OutputTokens, call.CostNanoUSD)
		span.Note("instructions", behavior)
		span.Note("outcome", call.Outcome)
		if err != nil {
			span.End(nil, trace.Warning, err.Error())
			return
		}
		span.End(got, trace.Normal, "")
	}()
	limited, cancel := context.WithTimeout(ctx, a.planner.tryTime)
	defer cancel()
	reply, err := a.planner.client.Messages.New(limited, anthropic.MessageNewParams{
		Model:        Model,
		MaxTokens:    maxOutputTokens,
		System:       []anthropic.TextBlockParam{{Text: whyInstructions}},
		Messages:     a.messages,
		Tools:        whyTools,
		ToolChoice:   anthropic.ToolChoiceUnionParam{OfAuto: &anthropic.ToolChoiceAutoParam{DisableParallelToolUse: anthropic.Bool(true)}},
		OutputConfig: anthropic.OutputConfigParam{Effort: whyEffort},
	})
	if err != nil {
		var refused *anthropic.Error // the service replied, with an error, which is free
		call.Unknown = !errors.As(err, &refused)
		return got, fmt.Errorf("ask the AI: %w", err)
	}
	count(&call, reply.Usage)
	call.Outcome = "rejected"
	if reply.StopReason != anthropic.StopReasonToolUse {
		return got, fmt.Errorf("the AI chose no step: %s", reply.StopReason)
	}
	for _, b := range reply.Content {
		if use, ok := b.AsAny().(anthropic.ToolUseBlock); ok {
			call.Outcome = "ok"
			a.tool = use.ID
			a.messages = append(a.messages, reply.ToParam())
			return why.Choice{Tool: use.Name, Input: use.Input}, nil
		}
	}
	return got, errors.New("the AI chose no step")
}
