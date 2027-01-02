package api

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"unpack/internal/answer"
	"unpack/internal/ask"
	"unpack/internal/metrics"
	"unpack/internal/plan"
)

const longestSearch = 100 // characters

type span struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// inWeek is a district on the week map. When its data is late, the figures are for the days that are
// complete, and LeftOut names the others. Without a complete day it has no figures at all.
type inWeek struct {
	Name      string     `json:"name"`
	Days      int        `json:"days"`
	Counted   string     `json:"counted,omitempty"`
	LeftOut   string     `json:"left_out,omitempty"`
	DataUntil *time.Time `json:"data_until,omitempty"` // when the data stops too early
	Orders    *int64     `json:"orders,omitempty"`
	Before    *int64     `json:"before,omitempty"`
	Change    string     `json:"change,omitempty"`
	Moved     bool       `json:"moved"` // enough to ask why
	Question  string     `json:"question"`
}

type inDay struct {
	Name      string     `json:"name"`
	DataUntil *time.Time `json:"data_until,omitempty"`
	Hours     []*int64   `json:"hours"` // null where the data is missing
}

// store has no figures when the data is incomplete, and no Before without a week to compare.
type store struct {
	Name   string  `json:"name"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Orders *int64  `json:"orders,omitempty"`
	Before *int64  `json:"before,omitempty"`
}

type stores struct {
	Complete bool    `json:"complete"`
	Stores   []store `json:"stores"`
	// Unassigned are orders that arrived without a store.
	Unassigned int64 `json:"unassigned"`
}

func addMap(mux *http.ServeMux, data metrics.Querier) {
	mux.HandleFunc("GET /api/map", func(w http.ResponseWriter, r *http.Request) {
		service, ok := serviceOf(r)
		week, weekOK := monday(r)
		day, dayOK := date(r.FormValue("day"))
		if !ok || !weekOK || (r.FormValue("day") != "" && !dayOK) {
			badMap(w)
			return
		}
		if dayOK {
			list, err := metrics.Day(r.Context(), data, service, day)
			if err != nil {
				brokenMap(w, r, err)
				return
			}
			out := make([]inDay, len(list))
			for i, d := range list {
				out[i] = inDay{d.District, lateFeed(d.Feed, day.AddDate(0, 0, 1)), d.Hours[:]}
			}
			reply(w, http.StatusOK, map[string]any{"day": day.Format(time.DateOnly), "districts": out})
			return
		}
		list, err := metrics.Week(r.Context(), data, service, week)
		if err != nil {
			brokenMap(w, r, err)
			return
		}
		out := make([]inWeek, len(list))
		for i, d := range list {
			v := inWeek{Name: d.District, Days: d.Days, DataUntil: lateFeed(d.Feed, week.AddDate(0, 0, 7))}
			before, after := int64(0), int64(0) // nothing to compare: no change to explain
			if d.Days > 0 {
				v.Orders = &d.Orders
			}
			if d.Days > 0 && d.Days < 7 {
				v.Counted, v.LeftOut = answer.WeekDays(week.Format(time.DateOnly), d.Days)
			}
			if d.Compared && d.Before > 0 {
				before, after = d.Before, d.Orders
				v.Before, v.Change = &d.Before, answer.ChangeInPercent(before, after)
			}
			v.Moved, v.Question = ask.MovedALot(before, after), ask.MapQuestion(service, d.District, before, after)
			out[i] = v
		}
		reply(w, http.StatusOK, map[string]any{"week": weekOf(week), "districts": out})
	})
	mux.HandleFunc("GET /api/map/stores", func(w http.ResponseWriter, r *http.Request) {
		service, ok := serviceOf(r)
		week, weekOK := monday(r)
		day, dayOK := date(r.FormValue("day"))
		district := r.FormValue("district")
		if !ok || !weekOK || (r.FormValue("day") != "" && !dayOK) || !slices.Contains(plan.Districts, district) {
			badMap(w)
			return
		}
		var out stores
		var err error
		if dayOK {
			out, err = storesOnDay(r.Context(), data, service, district, day)
		} else {
			out, err = storesInWeek(r.Context(), data, service, district, week)
		}
		if err != nil {
			brokenMap(w, r, err)
			return
		}
		reply(w, http.StatusOK, out)
	})
	mux.HandleFunc("GET /api/places", func(w http.ResponseWriter, r *http.Request) {
		text := strings.TrimSpace(r.FormValue("q"))
		if text == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) || utf8.RuneCountInString(text) > longestSearch {
			reply(w, http.StatusBadRequest, map[string]string{"error": "search for 1 to 100 characters"})
			return
		}
		places, err := metrics.Places(r.Context(), data, text)
		if err != nil {
			brokenMap(w, r, err)
			return
		}
		reply(w, http.StatusOK, map[string]any{"places": places})
	})
}

func storesInWeek(ctx context.Context, data metrics.Querier, service metrics.Service, district string, week time.Time) (stores, error) {
	districts, err := metrics.Week(ctx, data, service, week)
	if err != nil {
		return stores{}, err
	}
	var periods []metrics.Period
	for _, d := range districts {
		if d.District != district || d.Days == 0 {
			continue
		}
		days := func(name string, monday time.Time) metrics.Period {
			return metrics.Period{Name: name, From: monday.Format(time.DateOnly), To: monday.AddDate(0, 0, d.Days-1).Format(time.DateOnly)}
		}
		periods = append(periods, days("after", week))
		if d.Compared {
			periods = append(periods, days("before", week.AddDate(0, 0, -7)))
		}
	}
	return storesIn(ctx, data, service, district, periods)
}

func storesOnDay(ctx context.Context, data metrics.Querier, service metrics.Service, district string, day time.Time) (stores, error) {
	districts, err := metrics.Day(ctx, data, service, day)
	if err != nil {
		return stores{}, err
	}
	var periods []metrics.Period
	for _, d := range districts {
		if d.District == district && !slices.Contains(d.Hours[:], nil) {
			text := day.Format(time.DateOnly)
			periods = []metrics.Period{{Name: "after", From: text, To: text}}
		}
	}
	return storesIn(ctx, data, service, district, periods)
}

// storesIn is every store of a district, the biggest change first, or the most orders when there
// is nothing to compare. Without periods the data is incomplete and no store has a figure.
func storesIn(ctx context.Context, data metrics.Querier, service metrics.Service, district string, periods []metrics.Period) (stores, error) {
	sellers, err := metrics.Sellers(ctx, data, service, district)
	if err != nil {
		return stores{}, err
	}
	out := stores{Complete: len(periods) > 0, Stores: make([]store, len(sellers))}
	at := map[string]*store{}
	for i, s := range sellers {
		out.Stores[i] = store{Name: s.Name, Lat: s.Lat, Lon: s.Lon}
		at[s.Name] = &out.Stores[i]
	}
	if out.Complete {
		res, err := metrics.Measure(ctx, data, metrics.CompletedOrders, metrics.Filter{Service: service, Districts: []string{district}}, periods, metrics.BySeller)
		if err != nil {
			return stores{}, err
		}
		for _, s := range at { // a store without a row had no orders
			s.Orders = new(int64)
			if len(periods) > 1 {
				s.Before = new(int64)
			}
		}
		for _, row := range res.Rows {
			s, known := at[row.Key]
			switch {
			case known && row.Period == "after":
				*s.Orders = row.Value.Num
			case known:
				*s.Before = row.Value.Num
			case row.Period == "after":
				out.Unassigned += row.Value.Num
			}
		}
	}
	size := func(s store) int64 {
		switch {
		case s.Orders == nil:
			return 0
		case s.Before == nil:
			return *s.Orders
		}
		return max(*s.Orders-*s.Before, *s.Before-*s.Orders)
	}
	slices.SortFunc(out.Stores, func(a, b store) int { return cmp.Or(cmp.Compare(size(b), size(a)), cmp.Compare(a.Name, b.Name)) })
	return out, nil
}

func serviceOf(r *http.Request) (metrics.Service, bool) {
	s := metrics.Service(r.FormValue("service"))
	return s, s == metrics.Food || s == metrics.Groceries
}

// date reads a day the data covers, as the moment it starts in Singapore.
func date(text string) (time.Time, bool) {
	t, err := time.ParseInLocation(time.DateOnly, text, singapore)
	return t, err == nil && text >= plan.FirstDay && text <= plan.LastDay
}

// monday is the start of the week asked for, or of last week.
func monday(r *http.Request) (time.Time, bool) {
	if text := r.FormValue("week"); text != "" {
		t, ok := date(text)
		return t, ok && t.Weekday() == time.Monday
	}
	t, ok := date(plan.LastDay)
	return t.AddDate(0, 0, -6), ok
}

func weekOf(monday time.Time) span {
	return span{monday.Format(time.DateOnly), monday.AddDate(0, 0, 6).Format(time.DateOnly)}
}

// lateFeed is when a district's data stops, if that is before end.
func lateFeed(f metrics.Feed, end time.Time) *time.Time {
	if !f.CompleteUntil.Before(end) {
		return nil
	}
	t := f.CompleteUntil.In(singapore)
	return &t
}

func badMap(w http.ResponseWriter) {
	reply(w, http.StatusBadRequest, map[string]string{"error": "the map has no such service, district or date"})
}

func brokenMap(w http.ResponseWriter, r *http.Request, err error) {
	if r.Context().Err() == nil { // otherwise the visitor has left
		slog.ErrorContext(r.Context(), "map failed", "error", err)
	}
	reply(w, http.StatusInternalServerError, map[string]string{"error": "failed"})
}
