package answer

import (
	"strings"

	"unpack/internal/metrics"
	"unpack/internal/plan"
)

// Part is one thing that a follow-up can keep or change.
type Part struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// Parts are what is remembered of a question: its number, service, district and dates.
func Parts(p plan.Plan) []Part {
	def, _ := metrics.Get(p.Metric)
	w := work{plan: p, metric: def}
	service := string(p.Service)
	if service == "" {
		service = "food and groceries"
		if len(def.Services) == 1 {
			service = string(def.Services[0])
		}
	}
	dates := Dates(p.Dates.From, p.Dates.To)
	if p.Compare != nil {
		dates += ", against " + Dates(p.Compare.From, p.Compare.To)
	}
	return []Part{{"Number", strings.ToLower(def.Name[:1]) + def.Name[1:]}, {"Service", service}, {"District", w.areaPiece().Text}, {"Dates", dates}}
}

// Difference says what a follow-up changed and what it kept. Either can be empty.
func Difference(before, after plan.Plan) (changed, kept string) {
	var new, same []string
	a, b := Parts(before), Parts(after)
	for i := range b {
		was, is := a[i].Text, b[i].Text
		if b[i].Label == "Dates" {
			// The period to compare with follows from the dates, unless only that one changed.
			if *before.Dates != *after.Dates {
				was, is = Dates(before.Dates.From, before.Dates.To), Dates(after.Dates.From, after.Dates.To)
			} else if was == is {
				was, is = Dates(after.Dates.From, after.Dates.To), Dates(after.Dates.From, after.Dates.To)
			}
		}
		if was == is {
			same = append(same, is)
		} else {
			new = append(new, is+" instead of "+was)
		}
	}
	if before.Kind != after.Kind {
		new = append([]string{pick(after.Kind == plan.Explain, "why it moved, instead of how much it was", "how much it was, instead of why it moved")}, new...)
	}
	return strings.Join(new, ", "), strings.Join(same, ", ")
}
