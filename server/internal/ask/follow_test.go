package ask

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"unpack/internal/answer"
	"unpack/internal/metrics"
	"unpack/internal/plan"
)

// SPEC AC-38 to AC-41.
func TestFollowUps(t *testing.T) {
	ctx := context.Background()
	s, owner, _ := service(t, NewPlanner(""))
	count := func(table string) (n int) {
		t.Helper()
		if err := owner.QueryRow(ctx, "SELECT count(*) FROM ask_test_app."+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	questionsOf := func(list []FollowUp) (out []string) {
		for _, f := range list {
			out = append(out, f.Question+" | "+f.Note)
		}
		return out
	}
	const first = "tampines-food-orders"

	t.Run("suggestions are free and open again by address", func(t *testing.T) {
		r, err := s.Get(ctx, first)
		if err != nil || !r.Follow || len(r.Earlier) != 0 || r.Kept != "" {
			t.Fatalf("got %+v, %v", r, err)
		}
		if got := questionsOf(r.FollowUps); !slices.Equal(got, []string{"What about groceries? | Same district and dates", "And the week before? | Same district and service", "What about Pasir Ris? | The district next door"}) {
			t.Errorf("got %q", got)
		}
		for _, c := range []struct{ after, text, id, changed, kept, earlier string }{
			{first, "what about  GROCERIES?", first + "~groceries", "groceries instead of food", "completed orders, Tampines, 23 to 29 Nov", first},
			{first + "~groceries", "And the week before?", first + "~groceries~earlier", "16 to 22 Nov instead of 23 to 29 Nov", "completed orders, groceries, Tampines", first + " " + first + "~groceries"},
			{first, "What about Pasir Ris?", first + "~pasir-ris", "Pasir Ris instead of Tampines", "completed orders, food, 23 to 29 Nov", first},
		} {
			r, err := s.Ask(ctx, me, c.text, c.after, nil)
			if err != nil {
				t.Fatalf("%s: %v", c.text, err)
			}
			var earlier []string
			for _, e := range r.Earlier {
				earlier = append(earlier, e.ID)
			}
			if r.ID != c.id || r.Answer.Status != answer.Ready || r.Changed != c.changed || r.Kept != c.kept || strings.Join(earlier, " ") != c.earlier || r.Chosen != nil {
				t.Errorf("%s: got %s, changed %q, kept %q, earlier %v", c.text, r.ID, r.Changed, r.Kept, earlier)
			}
			again, err := s.Get(ctx, c.id)
			a, _ := json.Marshal(r)
			if b, _ := json.Marshal(again); err != nil || string(a) != string(b) {
				t.Errorf("%s: its address gives something else: %v", c.id, err)
			}
			if _, err := s.Why(ctx, me, first+"~groceries~food", nil); err != nil { // the plan of an example again
				t.Errorf("why after two follow-ups: %v", err)
			}
		}
		if count("questions")+count("daily_counts") != 0 {
			t.Error("a suggestion was stored or counted")
		}
	})
	t.Run("every suggestion has an address", func(t *testing.T) {
		n := 0
		for _, q := range slices.Concat(saved, onMap) {
			for _, f := range followUps(q.Plan) {
				n++
				got, _, err := s.find(ctx, q.ID+chosenMark+f.mark)
				if err != nil || got.Question != f.Question || got.After != q.ID || f.plan.Kind != q.Plan.Kind || f.plan.District == "Bedok" && q.Plan.District != "Bedok" {
					t.Errorf("%s after %s: got %+v, %v", f.Question, q.ID, got, err)
				}
			}
		}
		if n < 3*len(onMap) {
			t.Errorf("only %d suggestions", n)
		}
	})
	t.Run("nothing is suggested that has no answer", func(t *testing.T) {
		for want, p := range map[string]plan.Plan{
			"What about Pasir Ris? | The district next door":                         {Kind: plan.Explain, Metric: metrics.HoursOnline, Service: metrics.Food, District: "Tampines", Dates: &plan.Range{From: "2026-06-08", To: "2026-06-14"}, Compare: &plan.Range{From: "2026-06-01", To: "2026-06-07"}},
			"What about food only? | Same dates; And the month before? | Same dates": {Kind: plan.Lookup, Metric: metrics.CompletedOrders, Dates: &plan.Range{From: "2026-10-01", To: "2026-10-31"}},
			"What about food? | Same dates; And 21 to 22 Nov? | Same dates":          {Kind: plan.Lookup, Metric: metrics.CompletedOrders, Service: metrics.Groceries, Dates: &plan.Range{From: "2026-11-28", To: "2026-11-29"}},
			"": {Kind: plan.Refuse, Reason: plan.OffTopic},
		} {
			if got := strings.Join(questionsOf(followUps(p)), "; "); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	})
	t.Run("addresses nobody was given", func(t *testing.T) {
		for _, id := range []string{first + "~", first + "~~", first + "~bedok", first + "~food", first + "~why", "nope~groceries", "competitor~groceries", first + strings.Repeat("~groceries~food", 5)} {
			if _, err := s.Get(ctx, id); !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: got %v", id, err)
			}
			if _, err := s.Ask(ctx, me, "And then?", id, nil); !errors.Is(err, ErrNotFound) {
				t.Errorf("after %s: got %v", id, err)
			}
		}
		last, err := s.Get(ctx, first+strings.Repeat("~groceries~food", 4))
		if err != nil || len(last.FollowUps) != 0 || !last.Follow || len(last.Earlier) != mostEarlier {
			t.Errorf("the longest address: got %+v, %v", last, err)
		}
	})

	var typed *Result
	t.Run("a typed follow-up gives the AI the plan before, and nothing else of it", func(t *testing.T) {
		planner, _, body := standIn(t, aiReply{text: strings.Replace(tampines, `"Tampines"`, `"Woodlands"`, 1)})
		s.Planner = planner
		var err error
		if typed, err = s.Ask(ctx, me, "Same for Woodlands", first, nil); err != nil {
			t.Fatal(err)
		}
		if typed.Changed != "Woodlands instead of Tampines" || len(typed.Earlier) != 1 || count("questions") != 1 || count("daily_counts") == 0 {
			t.Errorf("got %+v", typed)
		}
		var sent struct {
			Messages []struct{ Content []struct{ Text string } }
		}
		if err := json.Unmarshal([]byte(body.Load().(string)), &sent); err != nil {
			t.Fatal(err)
		}
		want := `Plan before: {"kind":"explain","metric":"completed_orders","service":"food","district":"Tampines","dates":{"from":"2026-11-23","to":"2026-11-29"},"compare":{"from":"2026-11-16","to":"2026-11-22"}}`
		if len(sent.Messages) != 1 || len(sent.Messages[0].Content) != 2 || sent.Messages[0].Content[0].Text != want || sent.Messages[0].Content[1].Text != "Same for Woodlands" {
			t.Errorf("sent %+v", sent.Messages)
		}
		again, err := s.Get(ctx, typed.ID)
		if err != nil || again.Changed != typed.Changed || len(again.Earlier) != 1 {
			t.Errorf("read back: %+v, %v", again, err)
		}
		if next, err := s.Ask(ctx, me, "What about groceries?", typed.ID, nil); err != nil || next.ID != typed.ID+"~groceries" || len(next.Earlier) != 2 || count("questions") != 1 {
			t.Errorf("a suggestion after it: %+v, %v", next, err)
		}
	})
	t.Run("what to change is not clear", func(t *testing.T) {
		s.Planner, _, _ = standIn(t, aiReply{text: `{"kind":"refuse","reason":"unclear"}`})
		r, err := s.Ask(ctx, me, "And the other one?", typed.ID, nil)
		if err != nil || r.Kind != Refused || r.Answer != nil || !r.Follow || len(r.FollowUps) != 3 || len(r.Earlier) != 2 || len(r.Suggestions) != 0 {
			t.Fatalf("got %+v, %v", r, err)
		}
		if want := []answer.Part{{Label: "Number", Text: "completed orders"}, {Label: "Service", Text: "food"}, {Label: "District", Text: "Woodlands"}, {Label: "Dates", Text: "23 to 29 Nov, against 16 to 22 Nov"}}; !slices.Equal(r.Memory, want) {
			t.Errorf("remembers %v", r.Memory)
		}
		// Asking again there builds on the last answer.
		next, err := s.Ask(ctx, me, "What about groceries?", r.ID, nil)
		if err != nil || next.ID != typed.ID+"~groceries" {
			t.Errorf("got %+v, %v", next, err)
		}
	})
	t.Run("after a refusal alone there is nothing to remember", func(t *testing.T) {
		planner, _, body := standIn(t, aiReply{text: tampines})
		s.Planner = planner
		r, err := s.Ask(ctx, me, "What about Tampines?", "competitor", nil)
		if err != nil || len(r.Earlier) != 0 || r.Changed+r.Kept != "" || strings.Contains(body.Load().(string), `"text":"Plan before`) {
			t.Errorf("got %+v, %v", r, err)
		}
	})
	t.Run("the GMV chosen before is kept", func(t *testing.T) {
		october := `{"kind":"lookup","metric":"net_gmv","service":"food","district":"Tampines","dates":{"from":"2026-10-01","to":"2026-10-31"}}`
		s.Planner, _, _ = standIn(t, aiReply{text: october}, aiReply{text: october})
		r, err := s.Ask(ctx, me, "And GMV in October?", "tampines-food-gmv~net_gmv", nil)
		if err != nil || r.Kind != Answered || r.Changed != "October instead of 23 to 29 Nov" && r.Changed != "1 to 31 Oct instead of 23 to 29 Nov" {
			t.Errorf("got %+v, %v", r, err)
		}
		r, err = s.Ask(ctx, me, "And GMV in October?", first, nil)
		if err != nil || r.Kind != Clarify {
			t.Fatalf("GMV was not chosen before: %+v, %v", r, err)
		}
		if r, err = s.Choose(ctx, r.ID, metrics.NetGMV, nil); err != nil || len(r.Earlier) != 1 || !strings.HasPrefix(r.Changed, "how much it was, instead of why it moved, net GMV instead of completed orders") {
			t.Errorf("after the choice: %+v, %v", r, err)
		}
	})
	t.Run("a question of its own keeps nothing", func(t *testing.T) {
		s.Planner, _, _ = standIn(t, aiReply{text: `{"kind":"lookup","metric":"delivery_time","service":"groceries","district":"Punggol","dates":{"from":"2026-10-01","to":"2026-10-31"}}`})
		if r, err := s.Ask(ctx, me, "How long did grocery deliveries take in Punggol in October?", first, nil); err != nil || r.Kept != "" || r.Changed == "" {
			t.Errorf("got %+v, %v", r, err)
		}
	})
}
