// Package plan holds the only thing the AI may return: a choice from fixed lists.
// It never carries SQL or a figure (SPEC §4.1).
package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"unpack/internal/metrics"
)

// Kind is what Unpack will do with a question.
type Kind string

const (
	Lookup  Kind = "lookup"
	Explain Kind = "explain"
	Clarify Kind = "clarify"
	Refuse  Kind = "refuse"
)

// Reason says why a question is refused. Code holds the words shown for each.
type Reason string

const (
	OtherPlatform Reason = "other_platform" // about other apps or companies
	NotInData     Reason = "not_in_data"    // about something the data does not hold
	OutsideDates  Reason = "outside_dates"  // before or after the data, or a forecast
	Unsupported   Reason = "unsupported"    // ranks districts, or is about one seller
	OffTopic      Reason = "off_topic"      // not about delivery orders at all
	Unclear       Reason = "unclear"        // a follow-up that does not say what to change
)

var (
	kinds   = []Kind{Lookup, Explain, Clarify, Refuse}
	reasons = []Reason{OtherPlatform, NotInData, OutsideDates, Unsupported, OffTopic, Unclear}
	then    = []Kind{Lookup, Explain}
)

// GMVs are the metrics that "GMV" can mean. Asking back offers these.
var GMVs = []metrics.ID{metrics.NetGMV, metrics.GrossGMV}

// Districts are the 28 districts in the sample data.
var Districts = []string{
	"Ang Mo Kio", "Bedok", "Bishan", "Bukit Batok", "Bukit Merah", "Bukit Panjang", "Bukit Timah",
	"Choa Chu Kang", "Clementi", "Downtown Core", "Geylang", "Hougang", "Jurong East", "Jurong West",
	"Kallang", "Marine Parade", "Novena", "Pasir Ris", "Punggol", "Queenstown", "Sembawang",
	"Sengkang", "Serangoon", "Tampines", "Tanglin", "Toa Payoh", "Woodlands", "Yishun",
}

// Neighbours lists the districts that share a border, taken from the map's outlines.
var Neighbours = map[string][]string{
	"Ang Mo Kio":    {"Bishan", "Sengkang", "Serangoon", "Yishun"},
	"Bedok":         {"Geylang", "Hougang", "Marine Parade", "Tampines"},
	"Bishan":        {"Ang Mo Kio", "Serangoon", "Toa Payoh"},
	"Bukit Batok":   {"Bukit Panjang", "Bukit Timah", "Choa Chu Kang", "Clementi", "Jurong East"},
	"Bukit Merah":   {"Downtown Core", "Queenstown", "Tanglin"},
	"Bukit Panjang": {"Bukit Batok", "Bukit Timah", "Choa Chu Kang"},
	"Bukit Timah":   {"Bukit Batok", "Bukit Panjang", "Clementi", "Novena", "Queenstown", "Tanglin"},
	"Choa Chu Kang": {"Bukit Batok", "Bukit Panjang"},
	"Clementi":      {"Bukit Batok", "Bukit Timah", "Jurong East", "Queenstown"},
	"Downtown Core": {"Bukit Merah", "Kallang"},
	"Geylang":       {"Bedok", "Hougang", "Kallang", "Marine Parade", "Toa Payoh"},
	"Hougang":       {"Bedok", "Geylang", "Sengkang", "Serangoon", "Toa Payoh"},
	"Jurong East":   {"Bukit Batok", "Clementi", "Jurong West"},
	"Jurong West":   {"Jurong East"},
	"Kallang":       {"Downtown Core", "Geylang", "Marine Parade", "Novena", "Toa Payoh"},
	"Marine Parade": {"Bedok", "Geylang", "Kallang"},
	"Novena":        {"Bukit Timah", "Kallang", "Tanglin", "Toa Payoh"},
	"Pasir Ris":     {"Punggol", "Sengkang", "Tampines"},
	"Punggol":       {"Pasir Ris", "Sengkang"},
	"Queenstown":    {"Bukit Merah", "Bukit Timah", "Clementi", "Tanglin"},
	"Sembawang":     {"Woodlands", "Yishun"},
	"Sengkang":      {"Ang Mo Kio", "Hougang", "Pasir Ris", "Punggol", "Serangoon", "Yishun"},
	"Serangoon":     {"Ang Mo Kio", "Bishan", "Hougang", "Sengkang", "Toa Payoh"},
	"Tampines":      {"Bedok", "Pasir Ris"},
	"Tanglin":       {"Bukit Merah", "Bukit Timah", "Novena", "Queenstown"},
	"Toa Payoh":     {"Bishan", "Geylang", "Hougang", "Kallang", "Novena", "Serangoon"},
	"Woodlands":     {"Sembawang"},
	"Yishun":        {"Ang Mo Kio", "Sembawang", "Sengkang"},
}

// The sample data covers these days, both included (SPEC §3).
const FirstDay, LastDay = "2026-06-01", "2026-11-29"

// Range is a span of Singapore days, both included, written YYYY-MM-DD.
type Range struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Plan is one question, understood. An empty service means both; an empty district means all.
// Reason belongs to a refusal. Then belongs to asking back: what to do with the metric chosen.
type Plan struct {
	Kind     Kind            `json:"kind"`
	Reason   Reason          `json:"reason,omitempty"`
	Then     Kind            `json:"then,omitempty"`
	Metric   metrics.ID      `json:"metric,omitempty"`
	Service  metrics.Service `json:"service,omitempty"`
	District string          `json:"district,omitempty"`
	Dates    *Range          `json:"dates,omitempty"`
	Compare  *Range          `json:"compare,omitempty"`
}

// A question can be understood and still have no data. Parse turns these into refusals, so the
// visitor is told why.
var (
	errNotMeasured  = errors.New("the metric is not measured for this service")
	errOutsideDates = errors.New("the dates are outside the data")
)

// Parse reads a plan from AI output and rejects anything outside the fixed lists. Without
// comparison dates it adds the period before, when the data goes back that far.
func Parse(raw []byte) (Plan, error) {
	var p Plan
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Plan{}, fmt.Errorf("read plan: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Plan{}, errors.New("read plan: text after the plan")
	}
	switch err := p.validate(); {
	case errors.Is(err, errNotMeasured):
		return Plan{Kind: Refuse, Reason: NotInData}, nil
	case errors.Is(err, errOutsideDates):
		return Plan{Kind: Refuse, Reason: OutsideDates}, nil
	case err != nil:
		return Plan{}, fmt.Errorf("check plan: %w", err)
	}
	return p.complete(), nil
}

// complete drops what the kind has no use for and fills in the comparison dates.
func (p Plan) complete() Plan {
	switch p.Kind {
	case Refuse:
		return Plan{Kind: Refuse, Reason: p.Reason}
	case Clarify:
		p.Metric = ""
	default:
		p.Then = ""
	}
	p.Reason = ""
	if p.Compare == nil {
		p.Compare = p.Dates.previous()
	}
	if p.Compare == nil && (p.Kind == Explain || p.Then == Explain) {
		return Plan{Kind: Refuse, Reason: OutsideDates} // nothing to compare the first weeks with
	}
	return p
}

// previous is the month before a whole month, and otherwise the same weekdays just before. It is
// nil when the data does not go back that far.
func (r Range) previous() *Range {
	from, _ := time.Parse(time.DateOnly, r.From) // checked by validate
	to, _ := time.Parse(time.DateOnly, r.To)
	var out Range
	if from.Day() == 1 && to.Equal(from.AddDate(0, 1, -1)) {
		out = Range{from.AddDate(0, -1, 0).Format(time.DateOnly), from.AddDate(0, 0, -1).Format(time.DateOnly)}
	} else {
		days := int(to.Sub(from).Hours()/24) + 1
		back := -(days + 6) / 7 * 7 // whole weeks
		out = Range{from.AddDate(0, 0, back).Format(time.DateOnly), to.AddDate(0, 0, back).Format(time.DateOnly)}
	}
	if out.From < FirstDay {
		return nil
	}
	return &out
}

// Change is the same plan with something else in it, or false when that cannot be answered.
func (p Plan) Change(change func(*Plan)) (Plan, bool) {
	kind := p.Kind
	change(&p)
	if p.Metric == "" || p.validate() != nil {
		return Plan{}, false
	}
	p = p.complete()
	return p, p.Kind == kind
}

// Earlier is the same plan for the period before, or false when the data does not go back that far.
func (p Plan) Earlier() (Plan, bool) {
	if p.Dates == nil || p.Dates.previous() == nil {
		return Plan{}, false
	}
	return p.Change(func(p *Plan) { p.Dates, p.Compare = p.Dates.previous(), nil })
}

// Choose answers a question asked back. Only an offered metric is accepted.
func (p Plan) Choose(metric metrics.ID) (Plan, error) {
	if p.Kind != Clarify || !slices.Contains(GMVs, metric) {
		return Plan{}, fmt.Errorf("%q was not offered", metric)
	}
	p.Kind, p.Then, p.Metric = p.Then, "", metric
	return p, nil
}

// Schema is the format the AI must answer in, as JSON Schema, made from the same lists that
// Parse checks. Only a follow-up can be unclear.
func Schema(followUp bool) map[string]any {
	maybe := func(s map[string]any) map[string]any {
		return map[string]any{"anyOf": []any{s, map[string]any{"type": "null"}}}
	}
	object := func(properties map[string]any, required ...string) map[string]any {
		return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
	}
	day := map[string]any{"type": "string", "format": "date"}
	dates := maybe(object(map[string]any{"from": day, "to": day}, "from", "to"))
	allowed := slices.DeleteFunc(slices.Clone(reasons), func(r Reason) bool { return r == Unclear && !followUp })
	var ids []metrics.ID
	for _, d := range metrics.All() {
		ids = append(ids, d.ID)
	}
	return object(map[string]any{
		"kind":     oneOf(kinds),
		"reason":   maybe(oneOf(allowed)),
		"then":     maybe(oneOf(then)),
		"metric":   maybe(oneOf(ids)),
		"service":  maybe(oneOf([]metrics.Service{metrics.Food, metrics.Groceries})),
		"district": maybe(oneOf(Districts)),
		"dates":    dates,
		"compare":  dates,
	}, "kind", "reason", "then", "metric", "service", "district", "dates", "compare")
}

func oneOf[T ~string](values []T) map[string]any {
	return map[string]any{"type": "string", "enum": values}
}

func (p Plan) validate() error {
	if p.Metric != "" && metrics.Services(p.Metric) == nil {
		return fmt.Errorf("unknown metric %q", p.Metric)
	}
	if p.Service != "" && p.Service != metrics.Food && p.Service != metrics.Groceries {
		return fmt.Errorf("unknown service %q", p.Service)
	}
	if p.Metric != "" && p.Service != "" && !slices.Contains(metrics.Services(p.Metric), p.Service) {
		return errNotMeasured
	}
	if p.District != "" && !slices.Contains(Districts, p.District) {
		return fmt.Errorf("unknown district %q", p.District)
	}
	for _, r := range []*Range{p.Dates, p.Compare} {
		if err := r.validate(); err != nil {
			return err
		}
	}
	if p.Reason != "" && !slices.Contains(reasons, p.Reason) {
		return fmt.Errorf("unknown reason %q", p.Reason)
	}
	if p.Then != "" && !slices.Contains(then, p.Then) {
		return fmt.Errorf("unknown next step %q", p.Then)
	}
	switch p.Kind {
	case Refuse:
		if p.Reason == "" {
			return errors.New("refuse needs a reason")
		}
		return nil
	case Clarify:
		if p.Then == "" || p.Dates == nil {
			return errors.New("clarify needs a next step and dates")
		}
		return nil
	case Lookup, Explain:
		if p.Metric == "" || p.Dates == nil {
			return fmt.Errorf("%s needs a metric and dates", p.Kind)
		}
		return nil
	default:
		return fmt.Errorf("unknown kind %q", p.Kind)
	}
}

func (r *Range) validate() error {
	if r == nil {
		return nil
	}
	for _, day := range []string{r.From, r.To} {
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return fmt.Errorf("bad date %q", day)
		}
	}
	// YYYY-MM-DD sorts in date order.
	if r.From > r.To {
		return fmt.Errorf("dates %s to %s are reversed", r.From, r.To)
	}
	if r.From < FirstDay || r.To > LastDay {
		return errOutsideDates
	}
	return nil
}
