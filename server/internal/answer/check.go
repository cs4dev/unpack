package answer

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
)

// missingDay returns the first day asked about without any rows.
func (w *work) missingDay() string {
	for _, p := range w.periods() {
		for day := parse(p.From); !day.After(parse(p.To)); day = day.AddDate(0, 0, 1) {
			key := day.Format(time.DateOnly)
			found := false
			for _, r := range w.results["days"].Rows {
				found = found || r.Period == p.Name && r.Key == key
			}
			if !found {
				return key
			}
		}
	}
	return ""
}

// finish makes the last check. A figure that cannot be worked out, or no longer matches its query
// result, holds the whole answer back.
func (w *work) finish() error {
	if w.err == nil && w.out.Status != Held {
		w.fillReceipts()
	}
	problem := w.err
	if problem == nil {
		problem = w.verify()
	}
	if problem == nil {
		if w.out.Status == Ready {
			w.out.Passed = append(w.out.Passed, "Every number in the answer matches a query result")
		}
		return nil
	}
	slog.ErrorContext(w.ctx, "answer held back", "plan", w.plan, "error", problem)
	w.err = nil
	w.hold(Line{text("A figure in it does not match the result of its query.")})
	return w.verify()
}

// verify reads the finished answer. Plain text may hold no digits, and every figure is worked out
// again from the rows behind its receipt.
func (w *work) verify() error {
	for _, p := range w.out.pieces() {
		if p.Kind != Figure {
			if p.Kind == Text && strings.ContainsAny(p.Text, "0123456789") {
				return fmt.Errorf("number without a receipt in %q", p.Text)
			}
			continue
		}
		if !slices.ContainsFunc(w.out.Receipts, func(r *Receipt) bool { return r.ID == p.Receipt }) {
			return fmt.Errorf("figure %q has no receipt", p.Text)
		}
		again, err := w.results.write(p.calc)
		if err != nil {
			return fmt.Errorf("figure %q: %w", p.Text, err)
		}
		if again != p.Text {
			return fmt.Errorf("figure %q should be %q", p.Text, again)
		}
	}
	return nil
}

// pieces is every piece a screen can show.
func (a *Answer) pieces() []Piece {
	var out []Piece
	for _, l := range append([]Line{a.Headline, a.Caveat}, a.Lead...) {
		out = append(out, l...)
	}
	if a.LeftOut != nil {
		out = append(append(out, a.LeftOut.Title...), a.LeftOut.Text...)
	}
	for _, d := range a.Days {
		out = append(out, d.Value)
	}
	if a.Marker != nil {
		out = append(out, a.Marker.Label...)
	}
	tables := []*Table{a.Services, a.MadeOf, a.Sellers}
	for _, r := range a.Receipts {
		tables = append(tables, r.Table)
	}
	for _, t := range tables {
		if t == nil {
			continue
		}
		for _, r := range t.Rows {
			out = append(append(out, r.Name...), r.After)
			for _, p := range []*Piece{r.Before, r.Change} {
				if p != nil {
					out = append(out, *p)
				}
			}
		}
	}
	for _, c := range a.Checked {
		out = append(append(out, c.Scope...), c.Before, c.After, c.Change)
	}
	return out
}
