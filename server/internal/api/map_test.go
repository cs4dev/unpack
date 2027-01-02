package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"unpack/internal/ask"
	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/store/questions"
	"unpack/internal/store/storetest"
)

func TestMap(t *testing.T) {
	ctx := context.Background()
	owner, reader, _ := storetest.Load(t, "api_test")
	store, err := questions.Open(ctx, owner, "api_test_app")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := owner.Exec(ctx, "DROP SCHEMA api_test_app CASCADE"); err != nil {
			t.Error(err)
		}
	})
	site := New(fakeDB{}, reader, fakeAsker{}, everyone(t), "secret key", t.TempDir(), "test")
	get := func(path string, into any) int {
		t.Helper()
		w := httptest.NewRecorder()
		site.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if into != nil {
			if err := json.Unmarshal(w.Body.Bytes(), into); err != nil || w.Code != 200 {
				t.Fatalf("%s: %d %s", path, w.Code, w.Body)
			}
		}
		return w.Code
	}
	// Without an AI, only a question with a saved plan gets an answer.
	asker := &ask.Service{DB: reader, Store: store, Planner: ask.NewPlanner("")}

	for _, service := range []metrics.Service{metrics.Food, metrics.Groceries} {
		var week struct {
			Week      span
			Districts []inWeek
		}
		get("/api/map?service="+string(service), &week)
		if week.Week != (span{"2026-11-23", "2026-11-29"}) || len(week.Districts) == 0 {
			t.Fatalf("got %+v", week)
		}
		for _, d := range week.Districts {
			r, err := asker.Ask(ctx, ask.Visitor{}, d.Question, "", func(ask.Step) {})
			if err != nil {
				t.Errorf("%s: %v", d.Question, err)
				continue
			}
			if again, err := asker.Get(ctx, r.ID); err != nil || again.Question != d.Question {
				t.Errorf("%s: its address does not open it: %v", d.Question, err)
			}
			said := r.Answer.Headline.String()
			for _, l := range r.Answer.Lead {
				said += " " + l.String()
			}
			if d.Name == "Bedok" {
				if d.Days != 6 || d.Counted != "Mon 23 to Sat 28 Nov" || d.LeftOut != "Sun 29 Nov is left out" || d.DataUntil.Format("15:04") != "18:00" || r.Answer.LeftOut == nil {
					t.Errorf("late district: got %+v and %+v", d, r.Answer.LeftOut)
				}
			} else if d.Days != 7 || d.LeftOut != "" {
				t.Errorf("complete district: got %+v", d)
			}
			if orders := fmt.Sprint(*d.Orders); r.Answer.Status != "ready" || !strings.Contains(strings.ReplaceAll(said, ",", ""), orders) || !strings.Contains(said, strings.TrimLeft(d.Change, "+−")) {
				t.Errorf("%s: the map shows %s, %s; the answer says %q", d.Question, orders, d.Change, said)
			}
		}

		var day struct{ Districts []inDay }
		get("/api/map?day=2026-11-29&service="+string(service), &day)
		for _, d := range day.Districts {
			sum := int64(0)
			for h, n := range d.Hours {
				if missing := d.Name == "Bedok" && h >= 18; missing != (n == nil) {
					t.Errorf("%s at %d:00: missing is %v", d.Name, h, n == nil)
				}
				if n != nil {
					sum += *n
				}
			}
			res, err := metrics.Measure(ctx, reader, metrics.CompletedOrders, metrics.Filter{Service: service, Districts: []string{d.Name}},
				[]metrics.Period{{Name: "day", From: "2026-11-29", To: "2026-11-29"}}, metrics.Total)
			if err != nil || res.Rows[0].Value.Num != sum {
				t.Errorf("%s: the hours add up to %d, the day has %v, %v", d.Name, sum, res.Rows, err)
			}
		}
	}

	t.Run("the week before the data starts", func(t *testing.T) {
		var week struct{ Districts []inWeek }
		get("/api/map?service=food&week=2026-11-02", &week) // the small set's first week
		if d := week.Districts[0]; d.Orders == nil || d.Before != nil || d.Change != "" {
			t.Errorf("got %+v", d)
		}
		var empty struct{ Districts []inWeek }
		get("/api/map?service=food&week=2026-10-26", &empty) // the small set has nothing here
		if d := empty.Districts[0]; d.Days != 0 || d.Orders != nil {
			t.Errorf("no data: got %+v", d)
		}
	})

	t.Run("stores", func(t *testing.T) {
		list := func(query string) stores {
			var out stores
			get("/api/map/stores?"+query, &out)
			for _, s := range out.Stores {
				if s.Lat < 1.2 || s.Lat > 1.5 || s.Lon < 103.6 || s.Lon > 104.1 {
					t.Errorf("%s is at %v, %v", s.Name, s.Lat, s.Lon)
				}
			}
			return out
		}
		if s := list("service=food&district=Tampines").Stores[0]; s.Name != "Ah Seng Chicken Rice" || *s.Orders-*s.Before != -830 {
			t.Errorf("got %+v", s)
		}
		if n := list("service=food&district=Punggol").Unassigned; n != 243 { // 9,655 less 9,412, as in the approved answer
			t.Errorf("Punggol: %d orders without a store, want 243", n)
		}
		for _, when := range []string{"", "&day=2026-11-29"} {
			late := list("service=food&district=Bedok" + when)
			if when == "" { // the six complete days
				if s := late.Stores[0]; !late.Complete || s.Orders == nil || s.Before == nil {
					t.Errorf("late district: got %+v", s)
				}
			} else if late.Complete || len(late.Stores) == 0 || late.Stores[0].Orders != nil || late.Stores[0].Before != nil {
				t.Errorf("late district%s: got %+v", when, late)
			}
			// The stores and the orders without one add up to the district.
			for _, name := range []string{"Tampines", "Punggol", "Woodlands", "Bedok"} {
				if name == "Bedok" && when != "" {
					continue // no figures that day
				}
				var onMap struct {
					Districts []struct {
						Name   string
						Orders int64
						Hours  []int64
					}
				}
				get("/api/map?service=groceries"+when, &onMap)
				whole := int64(0)
				for _, d := range onMap.Districts {
					if d.Name == name {
						whole = d.Orders
						for _, n := range d.Hours {
							whole += n
						}
					}
				}
				got := list("service=groceries&district=" + name + when)
				sum := got.Unassigned
				for _, s := range got.Stores {
					sum += *s.Orders
				}
				if sum != whole || whole == 0 {
					t.Errorf("%s%s: stores add up to %d, the map has %d", name, when, sum, whole)
				}
			}
		}
		if s := list("service=food&district=Tampines&day=2026-11-28").Stores; s[0].Before != nil || *s[0].Orders < *s[1].Orders {
			t.Errorf("a day: got %+v", s[:2])
		}
	})

	t.Run("places", func(t *testing.T) {
		for _, c := range []struct {
			text, first string
			count       int // -1 for any
		}{
			{"tampines", "district Tampines", -1},
			{" PRATA corner ", "food Prata Corner", -1},
			{"Pantry Lane Mars", "groceries Pantry Lane Marsiling", 1},
			{"a", "district Bedok", 20},
			{"%", "", 0},
			{"'; DROP TABLE sellers; --", "", 0},
		} {
			var found struct{ Places []metrics.Place }
			get("/api/places?q="+url.QueryEscape(c.text), &found)
			first := ""
			if len(found.Places) > 0 {
				first = found.Places[0].Kind + " " + found.Places[0].Name
			}
			if c.text != "a" && first != c.first || c.count >= 0 && len(found.Places) != c.count {
				t.Errorf("%q: got %+v", c.text, found.Places)
			}
		}
	})

	for _, path := range []string{
		"/api/map", "/api/map?service=all", "/api/map?service=food&week=2026-11-24", "/api/map?service=food&week=2026-05-25",
		"/api/map?service=food&day=2026-11-30", "/api/map?service=food&day=2026-11-31", "/api/map?service=food&day=x",
		"/api/map/stores?service=food&district=Atlantis", "/api/map/stores?service=food&district=Bedok&day=2027-01-01", "/api/places", "/api/places?q=%00", "/api/places?q=%ff", "/api/places?q=" + strings.Repeat("a", 101),
	} {
		if code := get(path, nil); code != 400 {
			t.Errorf("%s: got %d, want 400", path, code)
		}
	}
}

// The map offers three questions for each of the 28 districts and both services.
func TestMapQuestions(t *testing.T) {
	asker := &ask.Service{}
	for _, c := range []struct {
		before, after int64
		want          string
	}{
		{18420, 16210, "Why did food orders drop in Toa Payoh last week?"},
		{100, 105, "Why did food orders rise in Toa Payoh last week?"},
		{1000, 1049, "How did food orders change in Toa Payoh last week?"},
		{0, 0, "How did food orders change in Toa Payoh last week?"},
	} {
		if got := ask.MapQuestion(metrics.Food, "Toa Payoh", c.before, c.after); got != c.want {
			t.Errorf("%d to %d: got %q", c.before, c.after, got)
		}
	}
	if len(plan.Districts) != 28 {
		t.Errorf("%d districts", len(plan.Districts))
	}
	if _, err := asker.Choose(context.Background(), "map-change-food-toa-payoh", metrics.NetGMV, nil); err != ask.ErrChoice {
		t.Errorf("a map question has nothing to choose: %v", err)
	}
}
