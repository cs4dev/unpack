package answer

import (
	"slices"
	"strings"
	"time"

	"unpack/internal/metrics"
	"unpack/internal/plan"
)

// Understood says how a question was read, before anything is measured.
func Understood(p plan.Plan) Line {
	if p.Dates == nil {
		return nil
	}
	w := work{plan: p}
	what := "GMV"
	if def, ok := metrics.Get(p.Metric); ok {
		w.metric = def
		what = strings.ToLower(def.Name[:1]) + def.Name[1:]
	}
	switch {
	case w.metric.Unit == metrics.Orders:
		what = strings.TrimSpace(w.what())
	case len(w.metric.Services) != 1: // the metric does not say which service it is about
		what += " for " + pick(p.Service == "", "food and groceries", string(p.Service))
	}
	l := Line{name(what), text(" in "), w.areaPiece(), text(", "), date(span(p.Dates.From, p.Dates.To, false))}
	if p.Compare != nil {
		l = append(l, text(" against "), date(span(p.Compare.From, p.Compare.To, false)))
	}
	return l
}

// Working is one line of a receipt's arithmetic.
type Working struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// mostRows is how many rows of a result a receipt shows itself.
const mostRows = 5

// fillReceipts adds the arithmetic and the rows behind a finished answer's figures.
func (w *work) fillReceipts() {
	for _, r := range w.out.Receipts {
		r.Table = w.receiptTable(r.ID)
		sentences := Line{}
		for _, l := range append([]Line{w.out.Headline}, w.out.Lead...) {
			sentences = append(sentences, l...)
		}
		for _, c := range w.out.Checked {
			sentences = append(sentences, c.Change)
		}
		for _, p := range sentences {
			if p.Receipt != r.ID || p.Kind != Figure {
				continue
			}
			for _, line := range w.results.working(p.calc) {
				if !slices.Contains(r.Working, line) {
					r.Working = append(r.Working, line)
				}
			}
		}
	}
}

// working writes a calculation out. Plain values need none.
func (r results) working(c calc) []Working {
	show := func(c calc) string {
		s, err := r.write(c)
		if err != nil {
			return "" // verify has worked the same figure out before
		}
		return s
	}
	difference := Working{"Change", show(calc{op: value, a: c.a}) + " − " + show(calc{op: value, a: c.b}) + " = " + show(calc{op: change, a: c.a, b: c.b})}
	switch c.op {
	case change, size:
		return []Working{difference}
	case percent, signed:
		return []Working{difference, {"As a share", show(calc{op: size, a: c.a, b: c.b}) + " ÷ " + show(calc{op: value, a: c.b}) + " = " + show(calc{op: percent, a: c.a, b: c.b})}}
	case share:
		part := show(calc{op: size, a: c.a, b: c.b})
		out := []Working{}
		if len(c.a) > 1 {
			var each []string
			sum := int64(0)
			for i := range c.a {
				a, unit, _ := r.sum(c.a[i : i+1])
				b, _, _ := r.sum(c.b[i : i+1])
				sum += rounded(a, unit) - rounded(b, unit)
				each = append(each, show(calc{op: size, a: c.a[i : i+1], b: c.b[i : i+1]}))
			}
			a, unit, _ := r.sum(c.a)
			b, _, _ := r.sum(c.b)
			if sum == rounded(a, unit)-rounded(b, unit) { // rounded dollars may not add up as shown
				out = append(out, Working{"Together", strings.Join(each, " + ") + " = " + part})
			}
		}
		return append(out, Working{"Share of the change", part + " ÷ " + show(calc{op: size, a: c.c, b: c.d}) + " = " + show(c)})
	}
	return nil
}

// receiptTable shows a short result in full. Long ones and daily ones are left to the query.
func (w *work) receiptTable(receipt string) *Table {
	res := w.results[receipt]
	var keys []string
	for _, row := range res.Rows {
		if _, err := time.Parse(time.DateOnly, row.Key); err == nil {
			return nil
		}
		if !slices.Contains(keys, row.Key) {
			keys = append(keys, row.Key)
		}
	}
	if len(keys) == 0 || len(keys) > mostRows {
		return nil
	}
	t := &Table{}
	add := func(label string, keys ...string) {
		row := TableRow{Name: Line{name(label)}}
		side := func(period string) *Piece {
			if _, _, err := w.results.sum(at(receipt, period, keys...)); err != nil {
				return nil // nothing was measured then
			}
			p := w.figure(receipt, calc{op: value, a: at(receipt, period, keys...)})
			return &p
		}
		now := side(after)
		if now == nil {
			return
		}
		row.After = *now
		if w.plan.Compare != nil {
			if row.Before = side(before); row.Before != nil {
				diff := w.figure(receipt, calc{op: change, a: at(receipt, after, keys...), b: at(receipt, before, keys...)})
				row.Change = &diff
			}
		}
		t.Rows = append(t.Rows, row)
	}
	if len(keys) == 1 && keys[0] == "" {
		add("Total")
		return t
	}
	for _, k := range keys {
		add(pick(k == "", "No "+w.noun(1)+" attached", k), k)
	}
	if len(keys) > 1 && res.Metric.Adds {
		add("Total", keys...)
	}
	return t
}

// Marker points at a day in the chart.
type Marker struct {
	Day     string `json:"day"`
	Label   Line   `json:"label"`
	Receipt string `json:"receipt"`
}

// markOffline finds the day from which the named sellers were online for less than half their
// usual hours until the end. Days are compared with the same position in the period before.
func (w *work) markOffline(sellers []string) error {
	const receipt = "offline_days"
	f := w.filter()
	f.Service, f.Sellers = metrics.Food, sellers
	if err := w.measure(receipt, metrics.HoursOnline, f, w.periods(), metrics.ByDay); err != nil {
		return err
	}
	var was, now []metrics.Row
	for _, r := range w.results[receipt].Rows {
		if r.Period == before {
			was = append(was, r)
		} else {
			now = append(now, r)
		}
	}
	if len(was) != len(now) {
		return nil
	}
	first := len(now)
	for first > 0 && now[first-1].Value.Num*100 < was[first-1].Value.Num*offlinePercent {
		first--
	}
	if first < len(now) {
		layout := pick(len(now) > 7, "2 Jan", "Mon")
		w.out.Marker = &Marker{now[first].Key, Line{text("Offline from "), date(parse(now[first].Key).Format(layout))}, receipt}
	}
	return nil
}
