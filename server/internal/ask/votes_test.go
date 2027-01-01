package ask

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"unpack/internal/trace"
)

// fakeLangfuse keeps the scores it gets by id, and has traces to delete on two pages, and a shared one.
type fakeLangfuse struct {
	down    bool
	scores  map[string]map[string]any
	deleted []string
}

func (f *fakeLangfuse) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	switch {
	case f.down:
		w.WriteHeader(http.StatusBadGateway)
	case r.URL.Path == "/api/public/scores":
		var score map[string]any
		_ = json.Unmarshal(body, &score)
		f.scores[score["id"].(string)] = score
	case r.Method == "DELETE":
		var in struct{ TraceIDs []string }
		_ = json.Unmarshal(body, &in)
		f.deleted = append(f.deleted, in.TraceIDs...)
	case r.URL.Query().Get("toStartTime") == "":
		w.WriteHeader(http.StatusBadRequest)
	case r.URL.Query().Get("cursor") == "":
		fmt.Fprint(w, `{"data":[{"traceId":"t1","public":false},{"traceId":"t1","public":false}],"meta":{"cursor":"more"}}`)
	default:
		fmt.Fprint(w, `{"data":[{"traceId":"t1","public":false},{"traceId":"shared","public":true},{"traceId":"t2","public":false}],"meta":{}}`)
	}
}

// SPEC AC-13 and §6.
func TestVotes(t *testing.T) {
	ctx := context.Background()
	planner, _, _ := standIn(t, aiReply{text: tampines})
	s, owner, _ := service(t, planner)
	s.Voted = make(chan struct{}, 1)
	otel.SetTracerProvider(sdk.NewTracerProvider())
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	fake := &fakeLangfuse{scores: map[string]map[string]any{}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	langfuse := trace.Langfuse{URL: srv.URL, Key: "secret"}
	count := func(table string) (n int) {
		t.Helper()
		if err := owner.QueryRow(ctx, "SELECT count(*) FROM ask_test_app."+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	vote := func(who, id string, yes bool, comment string) {
		t.Helper()
		if err := s.Vote(ctx, Visitor{ID: who}, id, yes, comment); err != nil {
			t.Fatalf("%s on %s: %v", who, id, err)
		}
	}

	typed, err := s.Ask(ctx, me, "What happened in Tampines?", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Ask(ctx, me, "Why did food orders drop in Tampines last week?", "", nil); err != nil {
		t.Fatal(err)
	}
	if count("traces") != 2 {
		t.Fatalf("%d traces remembered, want 2", count("traces"))
	}

	// Langfuse is down at first: the vote is kept, and sent later.
	fake.down = true
	vote("anna", typed.ID, false, "")
	s.sendVotes(ctx, langfuse)
	if count("votes WHERE NOT sent") != 1 {
		t.Error("an unsent vote counts as sent")
	}
	fake.down = false
	s.sendVotes(ctx, langfuse)
	vote("anna", typed.ID, false, "  wrong\nshop ") // the comment replaces the vote
	vote("ben", typed.ID, true, "")
	vote("ben", "tampines-food-orders", true, "")
	vote("ben", "woodlands-grocery-orders", true, "") // never asked, so there is no trace
	s.sendVotes(ctx, langfuse)
	if count("votes") != 4 || count("votes WHERE sent") != 3 || len(fake.scores) != 3 {
		t.Errorf("%d votes, %d sent, %d scores", count("votes"), count("votes WHERE sent"), len(fake.scores))
	}
	var wrong int
	traces := map[any]bool{}
	for _, score := range fake.scores {
		traces[score["traceId"]] = true
		if score["value"] == 0.0 {
			wrong++
			if score["comment"] != "wrong shop" {
				t.Errorf("comment %q", score["comment"])
			}
		}
		if raw, _ := json.Marshal(score); strings.Contains(string(raw), "anna") || strings.Contains(string(raw), "ben") {
			t.Errorf("a score names the visitor: %s", raw)
		}
	}
	if wrong != 1 || len(traces) != 2 {
		t.Errorf("%d wrong, on %d traces", wrong, len(traces))
	}

	for _, id := range []string{"nope", "competitor", "tampines-food-gmv"} {
		if err := s.Vote(ctx, me, id, false, ""); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: got %v", id, err)
		}
	}
	if err := s.Vote(ctx, me, typed.ID, false, strings.Repeat("é", MaxComment+1)); !errors.Is(err, ErrComment) {
		t.Errorf("long comment: got %v", err)
	}

	// 29 days stay, 31 go. The record of money spent stays.
	calls := count("ai_calls")
	age := func(days int) {
		t.Helper()
		if _, err := owner.Exec(ctx, fmt.Sprintf(`UPDATE ask_test_app.questions SET asked_at = now() - interval '%[1]d days';
			UPDATE ask_test_app.votes SET voted_at = now() - interval '%[1]d days';
			UPDATE ask_test_app.traces SET traced_at = now() - interval '%[1]d days'`, days)); err != nil {
			t.Fatal(err)
		}
	}
	age(29)
	s.deleteOld(ctx, langfuse, time.Now().Add(-kept))
	if count("questions") != 1 || count("votes") != 4 || count("traces") != 2 {
		t.Error("something younger than 30 days was deleted")
	}
	age(31)
	fake.deleted = nil
	s.deleteOld(ctx, langfuse, time.Now().Add(-kept))
	if count("questions")+count("votes")+count("traces") != 0 || count("ai_calls") != calls {
		t.Error("old questions, votes or traces are still there, or the record of money spent is not")
	}
	if !slices.Equal(fake.deleted, []string{"t1", "t2"}) {
		t.Errorf("deleted in Langfuse: %v", fake.deleted)
	}

	// Housekeep sends a vote soon after it is made, and ends with the server.
	running, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { s.Housekeep(running, langfuse); close(done) }()
	if _, err := s.Ask(ctx, me, "Why did food orders drop in Tampines last week?", "", nil); err != nil {
		t.Fatal(err)
	}
	vote("cy", "tampines-food-orders", true, "")
	for range 100 {
		if count("votes WHERE sent") == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	<-done
	if count("votes WHERE sent") != 1 {
		t.Error("the vote was not sent")
	}
}
