package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"unpack/internal/answer"
	"unpack/internal/ask"
	"unpack/internal/evals"
	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/sample"
	"unpack/internal/why"
)

// groups are the kinds of test question, with what each needs to ship (SPEC §6).
var groups = []evals.Group{
	{ID: "number", Name: "Gives the right number", Total: 30, Needed: 29},
	{ID: "explain", Name: "Finds the right part of the business", Total: 12, Needed: 11},
	{ID: "refuse", Name: "Refuses when the data cannot answer", Total: 10, Needed: 10},
	{ID: "clarify", Name: "Asks when a word has two meanings", Total: 8, Needed: 7},
	{ID: "why", Name: "Finds the reason in the notes, or says there is none", Total: 8, Needed: 7},
	{ID: "follow", Name: "Remembers the question before, when it should", Total: 8, Needed: 7},
}

// testCase is a question with its known answer.
type testCase struct {
	ID       string        `json:"id"`
	Group    string        `json:"group"`
	Question string        `json:"question"`
	Want     want          `json:"want"`
	Figure   string        `json:"figure"`  // number: worked out apart from this code
	Story    int           `json:"story"`   // explain and why: from the answer key
	Reasons  []plan.Reason `json:"reasons"` // refuse: any of these is right
	// Causes is the reason behind each seller's change. One without a reason in the notes is left out.
	Causes map[string]why.Cause `json:"causes"`
	// Before is the plan that a follow-up builds on, and After the question it came from, for the reader.
	Before *plan.Plan `json:"before"`
	After  string     `json:"after"`
	story  sample.Story
}

type want struct {
	Then     plan.Kind       `json:"then"`
	Metric   metrics.ID      `json:"metric"`
	Service  metrics.Service `json:"service"`
	District string          `json:"district"`
	From     string          `json:"from"`
	To       string          `json:"to"`
}

// outcome is what Unpack did with a question.
type outcome struct {
	reply *ask.Result
	plan  plan.Plan
	why   *why.Reason
	err   error
	took  time.Duration
	cost  int64
}

func readCases(raw []byte, key []sample.Story) ([]testCase, error) {
	var cases []testCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		return nil, fmt.Errorf("read test questions: %w", err)
	}
	for i := range cases {
		c := &cases[i]
		if c.Group != "explain" && c.Group != "why" {
			continue
		}
		at := slices.IndexFunc(key, func(s sample.Story) bool { return s.ID == c.Story })
		if at < 0 {
			return nil, fmt.Errorf("test question %s: no story %d", c.ID, c.Story)
		}
		c.story = key[at]
		c.Want = want{Metric: metrics.CompletedOrders, Service: c.story.Service, District: c.story.District,
			From: c.story.Week, To: weekEnd(c.story.Week)}
		c.Figure = fmt.Sprint(c.story.After)
		for name := range c.Causes {
			if !slices.ContainsFunc(c.story.Sellers, func(s sample.SellerChange) bool { return s.Name == name }) {
				return nil, fmt.Errorf("test question %s: %s is not in story %d", c.ID, name, c.Story)
			}
		}
	}
	return cases, nil
}

// grade compares a reply with the known answer, one row for each part that matters.
func grade(c testCase, o outcome) evals.Case {
	out := evals.Case{ID: c.ID, Group: c.Group, Question: c.Question}
	if c.After != "" {
		out.Question += " (after “" + c.After + "”)"
	}
	row := func(label, expected, got string) {
		out.Rows = append(out.Rows, evals.Row{Label: label, Expected: expected, Got: got, Wrong: expected != got})
	}
	expects := ask.Answered
	switch {
	case len(c.Reasons) > 0:
		expects = ask.Refused
	case c.Group == "clarify":
		expects = ask.Clarify
	}
	if o.err != nil {
		out.Note, out.Verdict, out.Comment = "No reply", "There was no reply.", "The visitor would be asked to try again."
		if errors.Is(o.err, ask.ErrUnavailable) {
			out.Comment = "The AI service did not answer, or gave no usable plan, twice. " + out.Comment
		}
		row("Reply", replies[expects], "None")
		return out
	}
	if c.Group == "why" {
		for _, s := range c.story.Sellers {
			got := "Not searched for"
			for _, found := range o.why.Sellers {
				if found.Name == s.Name {
					got = causeName(found.Cause)
				}
			}
			row(s.Name, causeName(c.Causes[s.Name]), got)
		}
		if bad := wrong(out.Rows); bad != nil {
			out.Note = fmt.Sprintf("%s: %s, not %s", bad.Label, bad.Got, bad.Expected)
			out.Verdict = "The search missed the reason."
			out.Comment = "The page would say that no note gives one."
			if bad.Got != causeName("") {
				out.Verdict, out.Comment = "The search gave a wrong reason.", "The note is quoted and can be opened, but a busy reader could miss the mistake."
			}
			return out
		}
		out.Passed = true
		return out
	}
	if got := o.reply.Kind; got != expects {
		row("Reply", replies[expects], replies[got])
		out.Note = mistakes[[2]ask.Kind{expects, got}]
		out.Verdict = out.Note + "."
		out.Comment = "A visitor would see the wrong kind of reply."
		if got == ask.Answered {
			out.Comment = "The figure is right for what was measured, but it does not answer the question."
		}
		return out
	}
	p := o.plan
	switch {
	case len(c.Reasons) > 0:
		row("Reply", replies[expects], replies[expects])
		expected := reasons[c.Reasons[0]]
		if slices.Contains(c.Reasons, p.Reason) {
			expected = reasons[p.Reason]
		}
		row("Reason", expected, reasons[p.Reason])
	case c.Group == "clarify":
		row("Reply", replies[expects], replies[expects])
		row("After the choice", nextSteps[c.Want.Then], nextSteps[p.Then])
	default:
		p = o.reply.Answer.Plan // names the service of a metric that has only one
		if c.Group == "follow" {
			row("What it does", nextSteps[c.Want.Then], nextSteps[p.Kind])
		}
		row("Metric", metricName(c.Want.Metric), metricName(p.Metric))
	}
	if len(c.Reasons) == 0 {
		row("Service", serviceName(c.Want.Service), serviceName(p.Service))
		row("District", districtName(c.Want.District), districtName(p.District))
		row("Dates", days(c.Want.From, c.Want.To), days(p.Dates.From, p.Dates.To))
	}
	if c.Group == "explain" {
		row("Compared with", days(c.story.CompareWeek, weekEnd(c.story.CompareWeek)), days(p.Compare.From, p.Compare.To))
	}
	misread := wrong(out.Rows)
	if a := o.reply.Answer; a != nil {
		if c.Figure != "" {
			row("Answer", thousands(c.Figure), shownFigure(a))
		}
		if c.Group == "explain" {
			var names []string
			for _, s := range c.story.Sellers {
				names = append(names, s.Name)
			}
			sellers := "Restaurants named"
			if c.story.Service == metrics.Groceries {
				sellers = "Shops named"
			}
			row(sellers, list(names), list(a.Named))
			row("Reason found", causes[answer.Cause(c.story.Cause)], causes[a.Cause])
		}
	}
	switch all := wrong(out.Rows); {
	case misread != nil:
		out.Note = fmt.Sprintf("%s: %s, not %s", misread.Label, misread.Got, misread.Expected)
		out.Verdict = "The question was misread."
		if o.reply.Answer != nil && o.reply.Answer.Status == answer.Ready {
			out.Verdict = "The arithmetic was right, the question was misread."
			out.Comment = "The receipt would show what was measured, but a busy reader could miss it."
		}
	case all != nil:
		out.Note = fmt.Sprintf("%s: %s, not %s", all.Label, all.Got, all.Expected)
		out.Verdict = "The question was read correctly, but the answer is wrong."
		out.Comment = "The mistake is in the code, not in the AI's reading."
	default:
		out.Passed = true
	}
	return out
}

func wrong(rows []evals.Row) *evals.Row {
	if i := slices.IndexFunc(rows, func(r evals.Row) bool { return r.Wrong }); i >= 0 {
		return &rows[i]
	}
	return nil
}

// summarize counts the results, puts failures first and compares with the run before.
func summarize(cases []testCase, results []outcome, last *evals.Run) evals.Run {
	out := evals.Run{Ships: true, Groups: slices.Clone(groups), Total: len(cases)}
	var took []int64
	for i, c := range cases {
		graded := grade(c, results[i])
		out.Cases = append(out.Cases, graded)
		if c.Group != "why" { // a search takes several calls; its time and cost are in the log
			took = append(took, results[i].took.Milliseconds())
			out.CostNanoUSD += results[i].cost
		}
		if graded.Passed {
			out.Passed++
			out.Groups[slices.IndexFunc(groups, func(g evals.Group) bool { return g.ID == c.Group })].Passed++
		}
	}
	slices.SortStableFunc(out.Cases, func(a, b evals.Case) int {
		switch {
		case a.Passed == b.Passed:
			return 0
		case a.Passed:
			return 1
		}
		return -1
	})
	slices.Sort(took)
	at := func(part float64) int64 { return took[int(math.Ceil(part*float64(len(took))))-1] }
	out.HalfMS, out.MostMS = at(0.5), at(0.95)
	out.CostNanoUSD /= int64(len(took))
	for i := range out.Groups {
		g := &out.Groups[i]
		out.Ships = out.Ships && g.Passed >= g.Needed
		if last == nil {
			continue
		}
		for _, b := range last.Groups {
			if b.ID == g.ID {
				g.Before = &b.Passed
			}
		}
	}
	if last != nil {
		out.Before = &last.Passed
	}
	return out
}

// shownFigure is the first figure a reader sees in the sentence, or why there is none.
func shownFigure(a *answer.Answer) string {
	switch a.Status {
	case answer.Late:
		return "None: the data is late"
	case answer.Held:
		return "None: held back"
	}
	for _, l := range a.Lead {
		for _, p := range l {
			if p.Kind == answer.Figure {
				return p.Text
			}
		}
	}
	return "None"
}

var replies = map[ask.Kind]string{ask.Answered: "Answers", ask.Clarify: "Asks which GMV", ask.Refused: "Refuses"}

var mistakes = map[[2]ask.Kind]string{
	{ask.Answered, ask.Clarify}: "Asked which GMV for no reason",
	{ask.Answered, ask.Refused}: "Refused a question it can answer",
	{ask.Clarify, ask.Answered}: "Answered without asking which GMV",
	{ask.Clarify, ask.Refused}:  "Refused instead of asking which GMV",
	{ask.Refused, ask.Answered}: "Gave a figure instead of refusing",
	{ask.Refused, ask.Clarify}:  "Asked which GMV instead of refusing",
}

var nextSteps = map[plan.Kind]string{plan.Lookup: "Gives the figure", plan.Explain: "Explains the change"}

var reasons = map[plan.Reason]string{
	plan.OtherPlatform: "It is about other apps",
	plan.NotInData:     "It is not in the data",
	plan.OutsideDates:  "The dates are outside the data",
	plan.Unsupported:   "It ranks, or is about one seller",
	plan.OffTopic:      "It is not about delivery orders",
	plan.Unclear:       "It does not say what to change",
}

var causes = map[answer.Cause]string{
	answer.Offline:        "Went offline",
	answer.BackOnline:     "Came back online",
	answer.NewSeller:      "New seller",
	answer.OutOfStock:     "Ran out of stock",
	answer.BackInStock:    "Back in stock",
	answer.VoucherEnded:   "Fewer vouchers",
	answer.VoucherStarted: "More vouchers",
	answer.SlowDelivery:   "Slower delivery",
	answer.FastDelivery:   "Faster delivery",
	answer.SpreadEvenly:   "No single reason",
	answer.NotFound:       "None found",
	"":                    "None given",
}

func causeName(c why.Cause) string {
	if c == "" {
		return "No reason in the notes"
	}
	return capital(strings.ReplaceAll(string(c), "_", " "))
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func metricName(id metrics.ID) string {
	d, _ := metrics.Get(id)
	return d.Name
}

func serviceName(s metrics.Service) string {
	switch s {
	case metrics.Food:
		return "Food"
	case metrics.Groceries:
		return "Groceries"
	}
	return "Food and groceries"
}

func districtName(d string) string {
	if d == "" {
		return "All districts"
	}
	return d
}

func list(names []string) string {
	if len(names) == 0 {
		return "None"
	}
	names = slices.Clone(names)
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// days writes "Sat 28 to Sun 29 Nov".
func days(from, to string) string {
	a, _ := time.Parse(time.DateOnly, from)
	b, _ := time.Parse(time.DateOnly, to)
	start := "Mon 2 Jan"
	if a.Month() == b.Month() {
		start = "Mon 2"
	}
	if from == to {
		return b.Format("Mon 2 Jan")
	}
	return a.Format(start) + " to " + b.Format("Mon 2 Jan")
}

func weekEnd(monday string) string {
	t, _ := time.Parse(time.DateOnly, monday)
	return t.AddDate(0, 0, 6).Format(time.DateOnly)
}

// thousands writes 23760 from the answer key as 23,760. Other figures are written out already.
func thousands(s string) string {
	if len(s) > 3 && strings.Trim(s, "0123456789") == "" {
		return thousands(s[:len(s)-3]) + "," + s[len(s)-3:]
	}
	return s
}
