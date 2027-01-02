package ask

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"unpack/internal/store/questions"
	"unpack/internal/trace"
)

// SPEC AC-43 to AC-47.
func TestUsage(t *testing.T) {
	ctx := context.Background()
	planner, _, _ := standIn(t, aiReply{text: tampines}, aiReply{text: `{"kind":"refuse","reason":"outside_dates"}`}, aiReply{status: 500}, aiReply{status: 500})
	s, owner, _ := service(t, planner)
	do := func(sql string) {
		t.Helper()
		if _, err := owner.Exec(ctx, strings.ReplaceAll(sql, "app.", "ask_test_app.")); err != nil {
			t.Fatal(err)
		}
	}
	usage := func() *Usage {
		t.Helper()
		u, err := s.Usage(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	check := func(what string, got, want any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", what, got, want)
		}
	}

	if u := usage(); u.Since != u.To || u.Total.Visits != 0 || len(u.Days) != 1 || len(u.Outcomes) != 0 {
		t.Errorf("before the first visit: %+v", u)
	}

	ask := func(who, text, after string) *Result {
		t.Helper()
		r, _ := s.Ask(ctx, Visitor{ID: who, Address: "here"}, text, after, nil)
		return r
	}
	s.Visit(ctx, "anna")
	s.Visit(ctx, "anna")
	typed := ask("anna", "What happened in Tampines?", "")
	ask("anna", typed.FollowUps[0].Question, typed.ID)
	ask("ben", "How will it be in December?", "") // never opened the site before
	ask("ben", "The AI is down", "")
	for _, q := range saved {
		ask("ben", q.Question, "")
	}
	ask("ben", "", "")          // no question
	ask("ben", "Same?", "nope") // no such answer
	gone, leave := context.WithCancel(ctx)
	leave()
	_, _ = s.Ask(gone, me, "Cancelled", "", nil)
	if _, err := s.Why(ctx, me, "tampines-food-orders", nil); err != nil {
		t.Fatal(err)
	}
	for who, yes := range map[string]bool{"anna": true, "ben": false} {
		if err := s.Vote(ctx, Visitor{ID: who}, typed.ID, yes, "secret words"); err != nil {
			t.Fatal(err)
		}
	}
	u := usage()
	if u.Total.CostNanoUSD == 0 {
		t.Error("the AI cost nothing")
	}
	u.Total.CostNanoUSD = 0
	check("total", u.Total, UsageWeek{From: u.From, To: u.To, Visits: 3, Questions: 10, Votes: 2, Right: 1})
	check("today", u.Days, []UsageDay{{u.To, 3, 7}})
	check("outcomes", u.Outcomes, []Tally{{"Answered", 4}, {"Could not be answered", 2}, {"Held back, or data was late", 2}, {"Asked which GMV was meant", 1}, {"Stopped: daily limit, or a failure", 1}})
	check("about", u.About, []Tally{{"Completed orders", 4}})
	check("refused", u.Refused, []Tally{{"About a forecast, or dates outside the data", 1}, {"About something the data does not hold", 1}})
	check("why", u.Why, []Tally{{"A note gave the reason", 1}})
	if raw, _ := json.Marshal(u); strings.Contains(string(raw), "anna") || strings.Contains(string(raw), "secret words") {
		t.Errorf("names a visitor or quotes one: %s", raw)
	}

	// Someone comes back within 30 days, and someone after longer.
	do(`INSERT INTO app.visits SELECT (now() AT TIME ZONE 'Asia/Singapore')::date - d, who, false FROM (VALUES (30, 'dora'), (31, 'eve')) AS v (d, who)`)
	s.Visit(ctx, "dora")
	s.Visit(ctx, "eve")
	u = usage()
	if u.Total.Visits != 7 || u.Total.Back != 1 {
		t.Errorf("%d visits, %d came back, want 7 and 1", u.Total.Visits, u.Total.Back)
	}

	// Deleting after 30 days changes no total. Votes from before the counting stay out.
	do(`UPDATE app.votes SET voted_at = now() - interval '31 days' WHERE yes; UPDATE app.votes SET voted_at = now() - interval '45 days' WHERE NOT yes;
		UPDATE app.visits SET day = day - 31 WHERE visitor IN ('anna', 'ben')`)
	before := usage()
	check("votes", []int64{before.Total.Votes, before.Total.Right}, []int64{1, 1})
	for range 2 {
		s.deleteOld(ctx, trace.Langfuse{}, time.Now().Add(-kept))
		check("after deleting", usage(), before)
	}
	var left int
	if err := owner.QueryRow(ctx, `SELECT (SELECT count(*) FROM ask_test_app.votes) + (SELECT count(*) FROM ask_test_app.visits WHERE visitor IN ('anna', 'ben', 'eve') AND NOT back AND day < (now() AT TIME ZONE 'Asia/Singapore')::date)`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d votes and browser ids are left, %v", left, err)
	}
}

func TestSummarize(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	use := func(d, what, outcome string, n int64) questions.Use {
		return questions.Use{Day: day(d), What: what, Outcome: outcome, Amount: n}
	}
	// Counting starts on a Saturday; today is a Tuesday.
	u := summarize(day("2027-01-12"), []questions.Use{
		use("2026-12-31", questions.Voted, questions.Right, 9), use("2027-01-01", questions.Cost, "", 9),
		use("2027-01-02", questions.Visit, questions.New, 2), use("2027-01-03", questions.Typed, outAskedBack, 3),
		use("2027-01-04", questions.Picked, outAskedBack, 4), use("2027-01-12", questions.Visit, questions.Back, 1),
	})
	var weeks []string
	for _, w := range u.Weeks {
		weeks = append(weeks, fmt.Sprint(w.From, " ", w.To, " ", w.Visits, w.Back, w.Questions, w.Votes, w.CostNanoUSD))
	}
	if want := []string{"2027-01-11 2027-01-12 1 1 0 0 0", "2027-01-04 2027-01-10 0 0 4 0 0", "2027-01-02 2027-01-03 2 0 3 0 0"}; !reflect.DeepEqual(weeks, want) {
		t.Errorf("weeks %q", weeks)
	}
	if u.Since != "2027-01-02" || len(u.Days) != 11 || u.Total.Questions != 7 {
		t.Errorf("%+v", u)
	}
	// Later, the last 12 weeks.
	u = summarize(day("2027-06-06"), []questions.Use{use("2027-01-02", questions.Visit, questions.New, 2), use("2027-03-15", questions.Visit, questions.New, 1)})
	if u.Since != "2027-01-02" || u.From != "2027-03-15" || len(u.Weeks) != 12 || len(u.Days) != 84 || u.Total.Visits != 1 {
		t.Errorf("%+v", u)
	}
}

func TestUsageLabels(t *testing.T) {
	for reason := range refusals {
		if refusalLabels[string(reason)] == "" {
			t.Errorf("no label for %s", reason)
		}
	}
}
