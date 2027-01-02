package answer

import (
	"context"
	"errors"
	"slices"
	"time"

	"unpack/internal/metrics"
	"unpack/internal/plan"
)

// Of says what Compare measures.
type Of string

const (
	OfSellers    Of = "sellers"
	OfDistrict   Of = "district"
	OfNeighbours Of = "neighbours"
)

// ErrNothing means there is nothing to measure: the metric does not exist for the service, or there is no data.
var ErrNothing = errors.New("there is nothing to measure")

// Compare measures one more metric in both periods of an explanation, with a receipt: a row for
// each of the sellers, or one for the district or for the districts next to it.
func (a Answerer) Compare(ctx context.Context, p plan.Plan, id metrics.ID, of Of, sellers []string) ([]Checked, *Receipt, error) {
	services := metrics.Services(id)
	if p.Service != "" && !slices.Contains(services, p.Service) {
		return nil, nil, ErrNothing
	}
	w, done, err := a.start(ctx, p)
	if err != nil {
		return nil, nil, err
	}
	defer done()
	f := w.filter()
	if len(services) == 1 {
		f.Service = services[0]
	}
	split, rows, scope := metrics.Total, []string{""}, Line{w.areaPiece()}
	switch of {
	case OfSellers:
		f.Sellers, split, rows = sellers, metrics.BySeller, sellers
	case OfNeighbours:
		// One with only some of the days is left out, because the finding cannot name the missing day.
		if f.Districts, _, _ = w.nextDoor(); len(f.Districts) == 0 {
			return nil, nil, ErrNothing
		}
		scope = names(f.Districts)
	}
	receipt := string(id) + "_" + string(of)
	if err := w.measure(receipt, id, f, w.periods(), split); err != nil {
		return nil, nil, err
	}
	def := w.results[receipt].Metric
	for _, key := range rows {
		if of == OfSellers {
			scope = Line{name(key)}
		}
		w.checked(def.Name, "", scope, receipt, w.moved(receipt, key) != 0, key)
	}
	if len(w.out.Checked) == 0 {
		return nil, nil, ErrNothing
	}
	if err := w.finish(); err != nil {
		return nil, nil, err
	}
	if w.out.Status != Ready {
		return nil, nil, errors.New("a figure does not match the result of its query")
	}
	return w.out.Checked, w.out.Receipts[0], nil
}

// OfflineFrom finds the day each seller went offline until the end of the dates: the first of the
// days with less than half the usual hours, or the shortened day just before them. Sellers that
// did not are left out.
func (a Answerer) OfflineFrom(ctx context.Context, p plan.Plan, sellers []string) (map[string]string, error) {
	out := map[string]string{}
	if p.Service == metrics.Groceries {
		return out, nil
	}
	w, done, err := a.start(ctx, p)
	if err != nil {
		return nil, err
	}
	defer done()
	for _, s := range sellers {
		res, err := metrics.Measure(ctx, w.db, metrics.HoursOnline, metrics.Filter{Service: metrics.Food, Sellers: []string{s}}, w.periods(), metrics.ByDay)
		if err != nil {
			return nil, err
		}
		if day := offlineFrom(res.Rows, true); day != "" {
			out[s] = day
		}
	}
	return out, nil
}

// offlineFrom compares each day with the same position in the period before.
func offlineFrom(rows []metrics.Row, shortened bool) string {
	var was, now []metrics.Row
	for _, r := range rows {
		if r.Period == before {
			was = append(was, r)
		} else {
			now = append(now, r)
		}
	}
	first := len(now)
	if len(was) != first {
		return ""
	}
	for first > 0 && now[first-1].Value.Num*100 < was[first-1].Value.Num*offlinePercent {
		first--
	}
	if first == len(now) {
		return ""
	}
	if shortened && first > 0 && now[first-1].Value.Num < was[first-1].Value.Num {
		first--
	}
	return now[first].Key
}

// Dates writes "24 to 29 Nov" or "Wed 25 Nov".
func Dates(from, to string) string { return span(from, to, false) }

// Noun is what n sellers of a service are called.
func Noun(s metrics.Service, n int) string { return (&work{plan: plan.Plan{Service: s}}).noun(n) }

// Names lists names in a sentence.
func Names(list []string) Line { return names(list) }

// Words makes a piece of plain text, which may hold no measured figure.
func Words(s string) Piece { return text(s) }

// DaysBetween counts the Singapore days from day to a moment.
func DaysBetween(day string, at time.Time) int {
	t := parse(at.In(singapore).Format(time.DateOnly))
	return int(t.Sub(parse(day)).Hours() / 24)
}

// Written writes a moment as "Wed 25 Nov 2026, 11:20".
func Written(at time.Time) string { return at.In(singapore).Format("Mon 2 Jan 2006, 15:04") }
