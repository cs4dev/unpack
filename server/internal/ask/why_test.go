package ask

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	"unpack/internal/trace"
	"unpack/internal/why"
)

// SPEC AC-32 to AC-36. What a reason may say is tested in package why.
func TestWhy(t *testing.T) {
	ctx := context.Background()
	s, owner, _ := service(t, NewPlanner(""))
	spans := tracetest.NewInMemoryExporter()
	otel.SetTracerProvider(sdk.NewTracerProvider(sdk.WithSyncer(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	number := func(sql string) (n int64) {
		t.Helper()
		if err := owner.QueryRow(ctx, "SELECT "+sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	asked := func() int64 {
		return number("coalesce(sum(amount), 0) FROM ask_test_app.daily_counts WHERE name = 'visitor'")
	}
	spent := func() int64 {
		return number("coalesce(sum(amount), 0) FROM ask_test_app.daily_counts WHERE name = 'spend'")
	}
	reasons := func() int64 { return number("count(*) FROM ask_test_app.reasons") }

	t.Run("examples are free", func(t *testing.T) {
		if len(recorded) != 2 {
			t.Fatalf("recorded.json has %d searches, want 2", len(recorded))
		}
		for id, headline := range map[string]string{
			"tampines-food-orders":     "Likely a power cut at two of them, and a broken tablet at the third",
			"woodlands-grocery-orders": "Likely late supplies",
		} {
			var steps int
			r, err := s.Why(ctx, me, id, func(why.Step) { steps++ })
			if err != nil || r.Headline != headline || steps != len(r.Steps) {
				t.Fatalf("%s: got %+v, %v after %d steps", id, r, err, steps)
			}
			if again, err := s.Reason(ctx, id); err != nil || again.Headline != headline {
				t.Errorf("%s: opened again: %+v, %v", id, again, err)
			}
		}
		if asked()+spent()+reasons() != 0 {
			t.Error("an example was counted or stored")
		}
	})
	t.Run("not offered", func(t *testing.T) {
		for _, id := range []string{"competitor", "tampines-food-gmv", "bedok-food-yesterday", "punggol-restaurants", "nope", "tampines-food-orders~why"} {
			if _, err := s.Why(ctx, me, id, nil); !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: got %v", id, err)
			}
		}
	})

	const (
		woodlands = `{"kind":"explain","reason":null,"then":null,"metric":"completed_orders","service":"food","district":"Woodlands","dates":{"from":"2026-11-09","to":"2026-11-15"},"compare":null}`
		search    = `{"about":"sellers","from":"2026-11-09","to":"2026-11-15","words":null}`
		district  = `{"about":"district","from":"2026-11-09","to":"2026-11-12","words":null}`
		none      = `{"reasons":[],"not_used":[]}`
	)
	s.Planner, _, _ = standIn(t, aiReply{text: woodlands})
	typed, err := s.Ask(ctx, me, "What happened in Woodlands?", "", nil)
	if err != nil || !typed.Why {
		t.Fatalf("got %+v, %v", typed, err)
	}
	before := spent()
	first, second, last := aiReply{tool: "search_notes", text: search}, aiReply{tool: "search_notes", text: district}, aiReply{tool: "report", text: none}

	t.Run("cut short", func(t *testing.T) {
		if _, err := s.Reason(ctx, typed.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("before any search: got %v", err)
		}
		s.Planner, _, _ = standIn(t, first, aiReply{status: 529}, aiReply{status: 529})
		var steps int
		if _, err := s.Why(ctx, me, typed.ID, func(why.Step) { steps++ }); !errors.Is(err, ErrUnavailable) || steps != 2 || reasons() != 0 {
			t.Errorf("got %v after %d steps, %d stored", err, steps, reasons())
		}
		s.Planner, _, _ = standIn(t, aiReply{text: "I think it was the rain."}, aiReply{text: "It was the rain."})
		if _, err := s.Why(ctx, me, typed.ID, nil); !errors.Is(err, ErrUnavailable) {
			t.Errorf("talk instead of steps: got %v", err)
		}
		leaving, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		s.Planner, _, _ = standIn(t, aiReply{tool: first.tool, text: first.text, wait: time.Second})
		if _, err := s.Why(leaving, me, typed.ID, nil); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("the visitor leaves: got %v", err)
		}
	})
	t.Run("one search is one question, made once for everyone", func(t *testing.T) {
		was, cost := asked(), spent()
		spans.Reset()
		planner, made, body := standIn(t, first, aiReply{status: 529}, second, last)
		s.Planner = planner
		r, err := s.Why(ctx, me, typed.ID, nil)
		if err != nil || r.Found || r.Headline != "No note says why" || made.Load() != 4 {
			t.Fatalf("got %+v, %v after %d calls", r, err, made.Load())
		}
		if asked() != was+1 || spent() != cost+3*(1800*inputNanoUSD+200*outputNanoUSD) || spent() == before {
			t.Errorf("counted %d questions and %d", asked()-was, spent()-cost)
		}
		// Notes reach the AI as the results of its own steps, never as instructions.
		var sent struct {
			System   []struct{ Text string }
			Messages []struct {
				Role    string
				Content []struct{ Type string }
			}
		}
		if err := json.Unmarshal([]byte(body.Load().(string)), &sent); err != nil {
			t.Fatal(err)
		}
		if len(sent.System) != 1 || sent.System[0].Text != why.Instructions() || len(sent.Messages) != 5 || sent.Messages[4].Content[0].Type != "tool_result" {
			t.Errorf("sent %+v", sent.Messages)
		}
		names := map[string]int{}
		for _, span := range spans.GetSpans() {
			names[span.Name]++
			for _, a := range span.Attributes {
				if a.Value.AsString() == me.ID || a.Value.AsString() == me.Address {
					t.Errorf("%s names the visitor", span.Name)
				}
			}
		}
		if names["find out why"] != 1 || names["choose a step"] != 4 {
			t.Errorf("spans: %v", names)
		}
		s.Planner = NewPlanner("")
		again, err := s.Why(ctx, Visitor{"someone", "else"}, typed.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := json.Marshal(r)
		if b, _ := json.Marshal(again); string(a) != string(b) || asked() != was+1 || reasons() != 1 {
			t.Errorf("searched again, or read back differently:\n%s\n%s", a, b)
		}
	})
	t.Run("at the limit there is no search", func(t *testing.T) {
		if _, err := owner.Exec(ctx, "DELETE FROM ask_test_app.reasons; UPDATE ask_test_app.daily_counts SET amount = 10 WHERE name = 'visitor'"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Why(ctx, me, typed.ID, nil); !errors.Is(err, ErrLimit) {
			t.Errorf("got %v", err)
		}
		if _, err := s.Why(ctx, me, "tampines-food-orders", nil); err != nil {
			t.Errorf("an example: %v", err)
		}
		// The most that all steps can cost must fit in the budget.
		if _, err := owner.Exec(ctx, "DELETE FROM ask_test_app.daily_counts WHERE name <> 'spend'"); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, "UPDATE ask_test_app.daily_counts SET amount = $1 WHERE name = 'spend'", int64(budgetNanoUSD-whyCalls*maxWhyTryNano+1)); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Why(ctx, me, typed.ID, nil); !errors.Is(err, ErrLimit) {
			t.Errorf("no budget: got %v", err)
		}
	})
	t.Run("votes and deletion", func(t *testing.T) {
		if _, err := owner.Exec(ctx, "DELETE FROM ask_test_app.daily_counts"); err != nil {
			t.Fatal(err)
		}
		if err := s.Vote(ctx, me, typed.ID+whyMark, true, ""); !errors.Is(err, ErrNotFound) {
			t.Errorf("a vote on no reason: got %v", err)
		}
		s.Planner, _, _ = standIn(t, first, second, last)
		if _, err := s.Why(ctx, me, typed.ID, nil); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{typed.ID, typed.ID + whyMark, "tampines-food-orders~why"} {
			if err := s.Vote(ctx, me, id, true, ""); err != nil {
				t.Errorf("%s: %v", id, err)
			}
		}
		if n := number("count(*) FROM ask_test_app.votes v JOIN ask_test_app.traces t ON t.question_id = v.question_id WHERE v.question_id LIKE '%~why'"); n != 2 {
			t.Errorf("%d votes on a reason have a trace, want 2", n)
		}
		s.deleteOld(ctx, trace.Langfuse{}, time.Now().Add(-time.Hour))
		if reasons() != 1 {
			t.Error("a new reason was deleted")
		}
		s.deleteOld(ctx, trace.Langfuse{}, time.Now().Add(time.Hour))
		if reasons() != 0 {
			t.Error("an old reason is still there")
		}
	})
}
