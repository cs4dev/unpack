package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"unpack/internal/answer"
	"unpack/internal/ask"
	"unpack/internal/plan"
	"unpack/internal/sample"
	"unpack/internal/why"
)

func allCases(t *testing.T) []testCase {
	t.Helper()
	set, err := sample.New("full")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := readCases(casesJSON, set.AnswerKey())
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

// right is the outcome that matches the known answer.
func right(c testCase) outcome {
	p := plan.Plan{Kind: plan.Lookup, Metric: c.Want.Metric, Service: c.Want.Service, District: c.Want.District, Dates: &plan.Range{From: c.Want.From, To: c.Want.To}}
	r := &ask.Result{Kind: ask.Answered}
	if c.Group == "why" {
		found := &why.Reason{}
		for _, s := range c.story.Sellers {
			found.Sellers = append(found.Sellers, why.Seller{Name: s.Name, Cause: c.Causes[s.Name]})
		}
		return outcome{why: found, took: time.Hour, cost: 1e9}
	}
	if c.Group == "follow" {
		p.Kind = c.Want.Then
	}
	switch {
	case len(c.Reasons) > 0:
		r.Kind, p = ask.Refused, plan.Plan{Kind: plan.Refuse, Reason: c.Reasons[0]}
	case c.Group == "clarify":
		r.Kind, p.Kind, p.Then = ask.Clarify, plan.Clarify, c.Want.Then
	default:
		r.Answer = &answer.Answer{Status: answer.Ready, Plan: p, Lead: []answer.Line{{{Kind: answer.Text, Text: "It was "}, {Kind: answer.Figure, Text: thousands(c.Figure)}}}}
		if c.Group == "explain" {
			r.Answer.Plan.Compare = &plan.Range{From: c.story.CompareWeek, To: weekEnd(c.story.CompareWeek)}
			r.Answer.Cause = answer.Cause(c.story.Cause)
			for _, s := range c.story.Sellers {
				r.Answer.Named = append(r.Answer.Named, s.Name)
			}
		}
	}
	return outcome{reply: r, plan: p, took: time.Second, cost: 100}
}

func TestCases(t *testing.T) {
	count, ids := map[string]int{}, map[string]bool{}
	for _, c := range allCases(t) {
		count[c.Group]++
		if ids[c.ID] || c.Question == "" {
			t.Errorf("%s is empty or twice there", c.ID)
		}
		ids[c.ID] = true
		if got := grade(c, right(c)); !got.Passed {
			t.Errorf("%s: the known answer itself fails: %+v", c.ID, got)
		}
	}
	for _, g := range groups {
		if count[g.ID] != g.Total {
			t.Errorf("%d questions for %s, want %d", count[g.ID], g.ID, g.Total)
		}
	}
}

func TestGradeFindsMistakes(t *testing.T) {
	cases := allCases(t)
	first := func(group string) testCase {
		return cases[slices.IndexFunc(cases, func(c testCase) bool { return c.Group == group })]
	}
	for _, c := range []struct {
		name, group string
		spoil       func(*outcome)
		note        string
	}{
		{"whole week, not the weekend", "number", func(o *outcome) {
			o.reply.Answer.Plan.Dates = &plan.Range{From: "2026-11-23", To: "2026-11-29"}
			o.reply.Answer.Lead[0][1].Text = "16,210"
		}, "Dates: Mon 23 to Sun 29 Nov, not Sat 28 to Sun 29 Nov"},
		{"right figure from the wrong metric", "number", func(o *outcome) { o.reply.Answer.Plan.Metric = "voucher_share" }, "Metric: Voucher share, not Completed orders"},
		{"both services, not one", "number", func(o *outcome) { o.reply.Answer.Plan.Service = "" }, "Service: Food and groceries, not Food"},
		{"wrong district", "number", func(o *outcome) { o.reply.Answer.Plan.District = "Bedok" }, "District: Bedok, not Tampines"},
		{"wrong figure", "number", func(o *outcome) { o.reply.Answer.Lead[0][1].Text = "5,281" }, "Answer: 5,281, not 5,280"},
		{"held back", "number", func(o *outcome) { o.reply.Answer.Status = answer.Held }, "Answer: None: held back, not 5,280"},
		{"refused", "number", func(o *outcome) { o.reply = &ask.Result{Kind: ask.Refused} }, "Refused a question it can answer"},
		{"AI down", "number", func(o *outcome) { *o = outcome{err: ask.ErrUnavailable} }, "No reply"},
		{"other failure", "refuse", func(o *outcome) { *o = outcome{err: errors.New("x")} }, "No reply"},
		{"a seller too many", "explain", func(o *outcome) { o.reply.Answer.Named = append(o.reply.Answer.Named, "Kopi Station 2") }, "Restaurants named: Kopi Station 2, not None"},
		{"another cause", "explain", func(o *outcome) { o.reply.Answer.Cause = answer.SlowDelivery }, "Reason found: Slower delivery, not Fewer vouchers"},
		{"another comparison", "explain", func(o *outcome) {
			o.reply.Answer.Plan.Compare = &plan.Range{From: "2026-10-26", To: "2026-11-01"}
		}, "Compared with: Mon 26 Oct to Sun 1 Nov, not Mon 2 to Sun 8 Nov"},
		{"gave a figure", "refuse", func(o *outcome) { o.reply = &ask.Result{Kind: ask.Answered} }, "Gave a figure instead of refusing"},
		{"refused for another reason", "refuse", func(o *outcome) { o.plan.Reason = plan.OffTopic }, "Reason: It is not about delivery orders, not It is about other apps"},
		{"picked a GMV", "clarify", func(o *outcome) { o.reply = &ask.Result{Kind: ask.Answered} }, "Answered without asking which GMV"},
		{"a wrong reason", "why", func(o *outcome) { o.why.Sellers[0].Cause = "broken_tablet" }, "Ah Seng Chicken Rice: Broken tablet, not Power cut"},
		{"a missed reason", "why", func(o *outcome) { o.why.Sellers[0].Cause = "" }, "Ah Seng Chicken Rice: No reason in the notes, not Power cut"},
		{"forgot the district", "follow", func(o *outcome) { o.reply.Answer.Plan.District = "" }, "District: All districts, not Tampines"},
		{"another kind of answer", "follow", func(o *outcome) { o.reply.Answer.Plan.Kind = plan.Lookup }, "What it does: Gives the figure, not Explains the change"},
		{"explains later", "clarify", func(o *outcome) { o.plan.Then = plan.Explain }, "After the choice: Explains the change, not Gives the figure"},
	} {
		tc := first(c.group)
		o := right(tc)
		c.spoil(&o)
		if got := grade(tc, o); got.Passed || got.Note != c.note || got.Verdict == "" || len(got.Rows) == 0 {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}
}

func TestSummarize(t *testing.T) {
	cases := allCases(t)
	results := make([]outcome, len(cases))
	for i, c := range cases {
		results[i] = right(c)
		if c.Group != "why" {
			results[i].took = time.Duration(i+1) * time.Second
		}
	}
	good := summarize(cases, results, nil)
	if !good.Ships || good.Passed != 76 || good.Before != nil || good.HalfMS != 34_000 || good.MostMS != 73_000 || good.CostNanoUSD != 100 {
		t.Errorf("got %+v", good)
	}
	for i, c := range cases {
		if c.Group == "refuse" { // all ten are needed
			results[i] = outcome{err: ask.ErrUnavailable}
			break
		}
	}
	bad := summarize(cases, results, &good)
	if bad.Ships || bad.Passed != 75 || *bad.Before != 76 || *bad.Groups[2].Before != 10 || bad.Cases[0].Passed || bad.Cases[0].Group != "refuse" || good.Groups[2].Passed != 10 {
		t.Errorf("got %+v", bad)
	}
}

func TestVersion(t *testing.T) {
	if a := behavior(); a != behavior() || !strings.Contains(a, ask.Behavior()+"-") {
		t.Errorf("got %q", a)
	}
}
