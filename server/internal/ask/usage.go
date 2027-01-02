package ask

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"unpack/internal/answer"
	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/store/questions"
	"unpack/internal/why"
)

const (
	usageWeeks = 12              // shown at most
	countTime  = 2 * time.Second // a visitor waits no longer for it
)

// Visit notes that a browser opened the site today. A failure is in the log only.
func (s *Service) Visit(ctx context.Context, visitor string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), countTime)
	defer cancel()
	if err := s.Store.Visit(ctx, visitor); err != nil {
		slog.WarnContext(ctx, "a visit was not counted", "error", err)
	}
}

// Outcomes of a question, and of "Find out why".
const (
	outAnswered  = "answered"
	outRefused   = "refused"
	outAskedBack = "asked_back"
	outHeld      = "held"
	outLate      = "late"
	outStopped   = "stopped" // by a limit or a failure
	outFound     = "found"
	outNone      = "none"
)

// count adds a question to today's totals.
func (s *Service) count(ctx context.Context, from Visitor, how string, r *Result, err error) {
	if err != nil {
		s.countStop(ctx, from, how, err)
		return
	}
	outcome, about := outAskedBack, ""
	switch {
	case r.Kind == Refused:
		outcome, about = outRefused, string(r.refusal)
	case r.Answer != nil && r.Answer.Status == answer.Held:
		outcome = outHeld
	case r.Answer != nil && r.Answer.Status == answer.Late:
		outcome = outLate
	case r.Answer != nil:
		outcome, about = outAnswered, string(r.Answer.Plan.Metric)
	}
	s.add(ctx, from, how, outcome, about)
}

func (s *Service) countWhy(ctx context.Context, from Visitor, r *why.Reason, err error) {
	switch {
	case err != nil:
		s.countStop(ctx, from, questions.Why, err)
	case r.Found:
		s.add(ctx, from, questions.Why, outFound, "")
	default:
		s.add(ctx, from, questions.Why, outNone, "")
	}
}

// countStop leaves out what the visitor cancelled, and addresses that do not exist.
func (s *Service) countStop(ctx context.Context, from Visitor, what string, err error) {
	if !errors.Is(err, ErrNotFound) && !errors.Is(ctx.Err(), context.Canceled) {
		s.add(ctx, from, what, outStopped, "")
	}
}

func (s *Service) add(ctx context.Context, from Visitor, what, outcome, about string) {
	s.Visit(ctx, from.ID) // for a page left open since yesterday
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), countTime)
	defer cancel()
	if err := s.Store.Count(ctx, what, outcome, about); err != nil {
		slog.WarnContext(ctx, "a question was not counted", "error", err)
	}
}

// Usage is how the site was used, from From to To, which is today.
type Usage struct {
	Since string      `json:"since"` // the first day counted
	From  string      `json:"from"`
	To    string      `json:"to"`
	Total UsageWeek   `json:"total"`
	Days  []UsageDay  `json:"days"`
	Weeks []UsageWeek `json:"weeks"` // the latest first
	// What came of the questions, what the answers were about, why some were refused, and what
	// "Find out why" found. The largest first, without zeros.
	Outcomes []Tally `json:"outcomes"`
	About    []Tally `json:"about"`
	Refused  []Tally `json:"refused"`
	Why      []Tally `json:"why"`
}

// UsageDay is the questions of one day.
type UsageDay struct {
	Day    string `json:"day"`
	Typed  int64  `json:"typed"`
	Picked int64  `json:"picked"`
}

// UsageWeek is the totals of some days.
type UsageWeek struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Visits      int64  `json:"visits"`
	Back        int64  `json:"back"`
	Questions   int64  `json:"questions"`
	Votes       int64  `json:"votes"`
	Right       int64  `json:"right"`
	CostNanoUSD int64  `json:"cost_nanousd"`
}

func (w *UsageWeek) add(u questions.Use) {
	switch u.What {
	case questions.Visit:
		w.Visits += u.Amount
		if u.Outcome == questions.Back {
			w.Back += u.Amount
		}
	case questions.Typed, questions.Picked:
		w.Questions += u.Amount
	case questions.Voted:
		w.Votes += u.Amount
		if u.Outcome == questions.Right {
			w.Right += u.Amount
		}
	case questions.Cost:
		w.CostNanoUSD += u.Amount
	}
}

// Tally is one line of a list of counts.
type Tally struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

var (
	outcomeLabels = map[string]string{
		outAnswered:  "Answered",
		outRefused:   "Could not be answered",
		outAskedBack: "Asked which GMV was meant",
		outHeld:      "Held back, or data was late",
		outLate:      "Held back, or data was late",
		outStopped:   "Stopped: daily limit, or a failure",
	}
	refusalLabels = map[string]string{
		string(plan.OtherPlatform): "About something the data does not hold",
		string(plan.NotInData):     "About something the data does not hold",
		string(plan.OutsideDates):  "About a forecast, or dates outside the data",
		string(plan.Unsupported):   "Ranks districts, or is about one store",
		string(plan.Unclear):       "A follow-up that was not clear",
		string(plan.OffTopic):      "Not about delivery orders",
	}
	whyLabels = map[string]string{
		outFound:   "A note gave the reason",
		outNone:    "No note gave a reason",
		outStopped: "Stopped: daily limit, or a failure",
	}
	aboutLabels = func() map[string]string {
		out := map[string]string{}
		for _, d := range metrics.All() {
			out[string(d.ID)] = d.Name
		}
		out[string(metrics.NetGMV)], out[string(metrics.GrossGMV)] = "Net or gross GMV", "Net or gross GMV"
		return out
	}()
)

// Usage adds up the days. Only totals come out, nothing about a single visitor.
func (s *Service) Usage(ctx context.Context) (*Usage, error) {
	today, uses, err := s.Store.Usage(ctx)
	if err != nil {
		return nil, err
	}
	return summarize(today, uses), nil
}

func summarize(today time.Time, uses []questions.Use) *Usage {
	// Votes and costs are older than the counting.
	since := today
	for _, u := range uses {
		if u.What != questions.Voted && u.What != questions.Cost && u.Day.Before(since) {
			since = u.Day
		}
	}
	from := monday(today).AddDate(0, 0, -7*(usageWeeks-1))
	if since.After(from) {
		from = since
	}
	date := func(t time.Time) string { return t.Format(time.DateOnly) }
	out := &Usage{Since: date(since), From: date(from), To: date(today), Total: UsageWeek{From: date(from), To: date(today)}}
	days := map[time.Time]int{}
	weeks := map[time.Time]int{}
	for d := from; !d.After(today); d = d.AddDate(0, 0, 1) {
		days[d] = len(out.Days)
		out.Days = append(out.Days, UsageDay{Day: date(d)})
		if _, ok := weeks[monday(d)]; !ok {
			weeks[monday(d)] = len(out.Weeks)
			out.Weeks = append(out.Weeks, UsageWeek{From: date(d)})
		}
		out.Weeks[weeks[monday(d)]].To = date(d)
	}
	outcomes, about, refused, reasons := map[string]int64{}, map[string]int64{}, map[string]int64{}, map[string]int64{}
	for _, u := range uses {
		i, shown := days[u.Day]
		if !shown {
			continue
		}
		out.Total.add(u)
		out.Weeks[weeks[monday(u.Day)]].add(u)
		switch u.What {
		case questions.Typed:
			out.Days[i].Typed += u.Amount
		case questions.Picked:
			out.Days[i].Picked += u.Amount
		case questions.Why:
			reasons[whyLabels[u.Outcome]] += u.Amount
			continue
		default:
			continue
		}
		outcomes[outcomeLabels[u.Outcome]] += u.Amount
		switch u.Outcome {
		case outAnswered:
			about[aboutLabels[u.About]] += u.Amount
		case outRefused:
			refused[refusalLabels[u.About]] += u.Amount
		}
	}
	slices.Reverse(out.Weeks)
	out.Outcomes, out.About, out.Refused, out.Why = tallies(outcomes), tallies(about), tallies(refused), tallies(reasons)
	return out
}

func monday(d time.Time) time.Time { return d.AddDate(0, 0, -(int(d.Weekday())+6)%7) }

func tallies(counts map[string]int64) []Tally {
	out := make([]Tally, 0, len(counts))
	for label, n := range counts {
		out = append(out, Tally{label, n})
	}
	slices.SortFunc(out, func(a, b Tally) int { return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Label, b.Label)) })
	return out
}
