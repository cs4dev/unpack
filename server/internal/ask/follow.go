package ask

import (
	"context"
	"strings"
	"time"

	"unpack/internal/answer"
	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/store/questions"
)

const (
	mostMarks   = 8 // in an id, so that an address cannot make the server work without end
	mostEarlier = 5 // questions shown above an answer
	markEarlier = "earlier"
)

// FollowUp is a question that code can suggest after an answer. It uses no AI and costs nothing
// (SPEC §4.8). Its id is the id of that answer and mark.
type FollowUp struct {
	Question string `json:"question"`
	Note     string `json:"note"`
	mark     string
	plan     plan.Plan
}

// followUps are the suggestions after a plan: the other service, the period before, and next door.
func followUps(p plan.Plan) (out []FollowUp) {
	if p.Kind != plan.Lookup && p.Kind != plan.Explain {
		return nil
	}
	add := func(mark, question, note string, next plan.Plan, ok bool) {
		if ok {
			out = append(out, FollowUp{question, note, mark, next})
		}
	}
	same := "Same dates"
	if p.District != "" {
		same = "Same district and dates"
	}
	if len(metrics.Services(p.Metric)) == 2 {
		other, question := metrics.Groceries, "What about groceries?"
		switch p.Service {
		case metrics.Groceries:
			other, question = metrics.Food, "What about food?"
		case "":
			other, question = metrics.Food, "What about food only?"
		}
		next, ok := p.Change(func(p *plan.Plan) { p.Service = other })
		add(string(other), question, same, next, ok)
	}
	if next, ok := p.Earlier(); ok {
		add(markEarlier, "And "+period(*p.Dates, *next.Dates)+"?", strings.Replace(same, "and dates", "and service", 1), next, ok)
	}
	// Any neighbour does. The last one is never Bedok, whose last day is incomplete.
	if near := plan.Neighbours[p.District]; len(near) > 0 {
		district := near[len(near)-1]
		next, ok := p.Change(func(p *plan.Plan) { p.District = district })
		add(strings.ToLower(strings.ReplaceAll(district, " ", "-")), "What about "+district+"?", "The district next door", next, ok)
	}
	return out
}

// period names the dates before some dates: "the week before", "the month before" or the dates.
func period(dates, before plan.Range) string {
	from, _ := time.Parse(time.DateOnly, dates.From) // from a checked plan
	to, _ := time.Parse(time.DateOnly, dates.To)
	switch {
	case from.Weekday() == time.Monday && to.Equal(from.AddDate(0, 0, 6)):
		return "the week before"
	case from.Day() == 1 && to.Equal(from.AddDate(0, 1, -1)):
		return "the month before"
	}
	return answer.Dates(before.From, before.To)
}

// remembered is the question that a follow-up to q builds on: q, or the last one before it with an
// answer. Without one a follow-up is a question like any other.
func (s *Service) remembered(ctx context.Context, q questions.Question) (questions.Question, bool, error) {
	for range mostEarlier {
		if q.Plan.Kind == plan.Lookup || q.Plan.Kind == plan.Explain {
			return q, true, nil
		}
		if q.After == "" {
			break
		}
		var err error
		if q, _, err = s.find(ctx, q.After); err != nil {
			return q, false, err
		}
	}
	return q, false, nil
}

// connect adds what belongs to a conversation: the questions before, what was kept from the last
// one, and what can be asked next.
func (s *Service) connect(ctx context.Context, r *Result, q questions.Question) error {
	r.FollowUps = offered(q)
	r.Follow = r.Answer != nil
	before := q
	for before.After != "" && len(r.Earlier) < mostEarlier {
		next, _, err := s.find(ctx, before.After)
		if err == ErrNotFound { // deleted after 30 days
			break
		}
		if err != nil {
			return err
		}
		before = next
		if len(r.Earlier) == 0 && before.Plan.Dates != nil && before.Plan.Metric != "" {
			switch {
			case q.Plan.Kind == plan.Refuse:
				r.Follow = true
				if q.Plan.Reason == plan.Unclear {
					r.Memory, r.FollowUps, r.Suggestions = answer.Parts(before.Plan), offered(before), nil
				}
			case q.Plan.Metric != "":
				r.Changed, r.Kept = answer.Difference(before.Plan, q.Plan)
			}
		}
		r.Earlier = append([]Suggestion{{before.ID, before.Question}}, r.Earlier...)
	}
	return nil
}

func offered(q questions.Question) []FollowUp {
	if strings.Count(q.ID, chosenMark) >= mostMarks {
		return nil
	}
	return followUps(q.Plan)
}
