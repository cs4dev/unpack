package answer

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/store/storetest"
)

func planFor(t *testing.T, kind, metric, service, district, dates, compare string) plan.Plan {
	t.Helper()
	m := map[string]any{"kind": kind, "metric": metric}
	if service != "" {
		m["service"] = service
	}
	if district != "" {
		m["district"] = district
	}
	for k, v := range map[string]string{"dates": dates, "compare": compare} {
		if from, to, ok := strings.Cut(v, " "); ok {
			m[k] = plan.Range{From: from, To: to}
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	p, err := plan.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if compare == "" {
		p.Compare = nil
	}
	return p
}

const lastWeek, weekBefore = "2026-11-23 2026-11-29", "2026-11-16 2026-11-22"

func lead(a *Answer) string {
	var out []string
	for _, l := range a.Lead {
		out = append(out, l.String())
	}
	return strings.Join(out, " ")
}

func table(t *Table) string {
	var out []string
	for _, r := range t.Rows {
		s := r.Name.String()
		if r.Before != nil {
			s += " " + r.Before.Text
		}
		s += " " + r.After.Text
		if r.Change != nil {
			s += " " + r.Change.Text
		}
		out = append(out, s)
	}
	return strings.Join(out, " | ")
}

func TestAnswers(t *testing.T) {
	ctx := context.Background()
	_, reader, set := storetest.Load(t, "answer_test")
	ask := func(t *testing.T, p plan.Plan) *Answer {
		t.Helper()
		a, err := Answerer{DB: reader}.Answer(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		checkReceipts(t, reader, a)
		return a
	}
	same := func(t *testing.T, what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s:\n got %s\nwant %s", what, got, want)
		}
	}

	// Words and figures below are typed from the approved mockup.
	t.Run("Tampines", func(t *testing.T) {
		a := ask(t, planFor(t, "explain", "completed_orders", "food", "Tampines", lastWeek, weekBefore))
		same(t, "headline", a.Headline.String(), "Three restaurants that went offline make up most of the drop")
		same(t, "lead", lead(a), "Tampines had 16,210 completed food orders last week, down 12.0% from 18,420. Three restaurants make up 81% of the fall. Their time online fell from 231 hours to 74 hours.")
		same(t, "caveat", a.Caveat.String(), "The drop and the offline hours happened together. The data does not say why the restaurants went offline.")
		same(t, "sellers", table(a.Sellers), "Ah Seng Chicken Rice 1,140 310 −830 | Prata Corner 905 265 −640 | Kopi Station 2 610 290 −320 | 412 other restaurants 15,765 15,345 −420 | Tampines 18,420 16,210 −2,210")
		var days, checked []string
		for _, d := range a.Days {
			days = append(days, d.Value.Text)
		}
		same(t, "days", strings.Join(days, " "), "2,310 2,280 2,350 2,420 2,890 3,150 3,020 2,290 2,260 1,990 1,980 2,410 2,700 2,580")
		for _, c := range a.Checked {
			checked = append(checked, fmt.Sprint(c.Question, " ", c.Scope, " ", c.Before.Text, " ", c.After.Text, " ", c.Change.Text, " ", c.Moved))
		}
		same(t, "checked", strings.Join(checked, "\n"), strings.Join([]string{
			"Was delivery slower? Median delivery time, Tampines 27 min 28 min +1 min false",
			"Were there fewer vouchers? Orders using a voucher, Tampines 22.1% 21.8% −0.3 points false",
			"Were nearby districts down too? Completed food orders, Bedok and Pasir Ris, Mon 23 to Sat 28 Nov. Sun 29 Nov is left out: Bedok data stops at 18:00 that day. Tampines fell 11.5% on the same days. 34,441 35,410 +2.8% false"}, "\n"))
		r := a.Receipts[0]
		same(t, "receipt", strings.Join([]string{r.Name, r.Filters, r.Dates, r.DataUpTo, fmt.Sprint(r.Complete)}, " / "),
			"Completed orders / Service is food. District is Tampines. / 23 to 29 Nov 2026, against 16 to 22 Nov 2026 / Sun 29 Nov 2026, 23:59 / true")
		working, tables := map[string]string{}, map[string]string{}
		for _, r := range a.Receipts {
			for _, l := range r.Working {
				working[r.ID] += l.Text + "; "
			}
			if r.Table != nil {
				tables[r.ID] = table(r.Table)
			}
		}
		same(t, "arithmetic", working["total"], "16,210 − 18,420 = −2,210; 2,210 ÷ 18,420 = 12.0%; ")
		same(t, "arithmetic by seller", working["sellers"], "830 + 640 + 320 = 1,790; 1,790 ÷ 2,210 = 81%; ")
		same(t, "hours", tables["seller_hours"], "Ah Seng Chicken Rice 84 hours 25 hours −59 hours | Kopi Station 2 56 hours 22 hours −34 hours | Prata Corner 91 hours 27 hours −64 hours | Total 231 hours 74 hours −157 hours")
		same(t, "marker", a.Marker.Day+" "+a.Marker.Label.String(), "2026-11-25 Offline from Wed")
		same(t, "understood", Understood(a.Plan).String(), "completed food orders in Tampines, 23 to 29 Nov against 16 to 22 Nov")
	})
	t.Run("Woodlands", func(t *testing.T) {
		a := ask(t, planFor(t, "explain", "completed_orders", "groceries", "Woodlands", lastWeek, weekBefore))
		same(t, "headline", a.Headline.String(), "One shop makes up most of the drop")
		same(t, "lead", lead(a), "Woodlands had 4,180 completed grocery orders last week, down 14.0% from 4,860. Basket Hub Woodlands makes up 90% of the fall. Its out-of-stock rate rose from 6.1% to 19.4%.")
		same(t, "caveat", a.Caveat.String(), "Orders fell in the week the shop ran out of more products. The data does not say which came first, or why.")
		same(t, "sellers", table(a.Sellers), "Basket Hub Woodlands 2,140 1,530 −610 | Daily Crate Causeway 1,620 1,575 −45 | Pantry Lane Marsiling 1,100 1,075 −25 | Woodlands 4,860 4,180 −680")
	})
	t.Run("net GMV", func(t *testing.T) {
		a := ask(t, planFor(t, "lookup", "net_gmv", "food", "Tampines", lastWeek, weekBefore))
		same(t, "headline", a.Headline.String(), "Net GMV was S$362,616, down 11.4%")
		same(t, "parts", table(a.MadeOf), "Gross GMV S$450,369 S$398,766 −S$51,603 | Vouchers −S$35,980 −S$31,240 +S$4,740 | Refunds −S$5,205 −S$4,910 +S$295 | Net GMV S$409,184 S$362,616 −S$46,568")
	})
	t.Run("late", func(t *testing.T) {
		a := ask(t, planFor(t, "lookup", "completed_orders", "food", "Bedok", "2026-11-29 2026-11-29", ""))
		same(t, "answer", fmt.Sprint(a.Status, ": ", a.Headline, ". ", lead(a)), "late: Yesterday is not complete yet. Bedok data stops at 18:00 on Sun 29 Nov. A count now would look like a drop that did not happen. The last complete day is Sat 28 Nov: 3,870 completed food orders.")
		if a.LeftOut != nil || len(a.Receipts) != 1 {
			t.Errorf("got %+v with %d receipts", a.LeftOut, len(a.Receipts))
		}
	})
	t.Run("a missing day is named", func(t *testing.T) {
		const sixDays = "Mon 23 to Sat 28 Nov"
		a := ask(t, planFor(t, "lookup", "completed_orders", "food", "Bedok", lastWeek, weekBefore))
		same(t, "answer", fmt.Sprint(a.Headline, ". ", lead(a)), "Bedok is up 4.7% over the six complete days. Bedok had 21,060 completed food orders from "+sixDays+", up 4.7% from 20,116 on the same days the week before.")
		same(t, "left out", fmt.Sprint(a.LeftOut.Title, " ", a.LeftOut.Text, " ", a.LeftOut.Days, a.LeftOut.Counted, len(a.Days)), "Sun 29 Nov is left out. Bedok data stops at 18:00 that day. Sun 22 Nov is left out too, so both weeks have the same six days. [2026-11-29] 23 to 28 Nov against 16 to 21 Nov 12")
		r := a.Receipts[0]
		same(t, "receipt", fmt.Sprint(r.Dates, " / ", r.LeftOut, " / ", r.DataUpTo, " / ", r.Complete), "23 to 28 Nov 2026, against 16 to 21 Nov 2026 / Sun 29 Nov 2026, and Sun 22 Nov 2026 to match. / Sun 29 Nov 2026, 18:00 / true")
		same(t, "plan", a.Plan.Dates.To+" "+a.Plan.Compare.To, "2026-11-29 2026-11-22")
		for _, c := range []struct {
			plan plan.Plan
			want string // how the days that count are named, and what is left out
		}{
			{planFor(t, "lookup", "delivery_time", "food", "", lastWeek, ""), "from " + sixDays + ".|Sun 29 Nov is left out for every district. Bedok data stops at 18:00 that day."},
			{planFor(t, "lookup", "completed_orders", "food", "Bedok", "2026-11-28 2026-11-29", ""), "on Sat 28 Nov.|Sun 29 Nov is left out. Bedok data stops at 18:00 that day."},
			{planFor(t, "lookup", "completed_orders", "food", "Bedok", "2026-11-15 2026-11-29", "2026-11-02 2026-11-13"), "from 15 to 28 Nov, up|Sun 29 Nov is left out. Bedok data stops at 18:00 that day."}, // the other period is shorter
			{planFor(t, "lookup", "voucher_share", "food", "Bedok", "2026-11-16 2026-11-22", lastWeek), "from Mon 16 to Sat 21 Nov, |Sun 22 Nov is left out. Bedok data stops at 18:00 on Sun 29 Nov. Sun 29 Nov is left out too, so both weeks have the same six days."},
			{planFor(t, "explain", "completed_orders", "groceries", "Bedok", lastWeek, weekBefore), "3,116 completed grocery orders from " + sixDays + ", up 8.3% from 2,877 on the same days the week before.|Sun 29 Nov is left out."},
			{planFor(t, "explain", "net_gmv", "", "Bedok", lastWeek, weekBefore), "from " + sixDays + "|Sun 29 Nov is left out."},
		} {
			a := ask(t, c.plan)
			if a.LeftOut == nil {
				t.Errorf("%+v: nothing is named as left out", c.plan)
				continue
			}
			said, gone := lead(a), a.LeftOut.Title.String()+" "+a.LeftOut.Text.String()
			t.Logf("%s: %s. %s / %s", a.Status, a.Headline, said, gone)
			words, missing, _ := strings.Cut(c.want, "|")
			if a.Status != Ready || !strings.Contains(said, words) || !strings.Contains(gone, missing) {
				t.Errorf("want %s", c.want)
			}
			for _, r := range a.Receipts {
				if !r.Complete || r.LeftOut == "" {
					t.Errorf("receipt %s does not name the missing day", r.ID)
				}
			}
		}
	})
	t.Run("held", func(t *testing.T) {
		a := ask(t, planFor(t, "explain", "completed_orders", "food", "Punggol", lastWeek, weekBefore))
		same(t, "answer", fmt.Sprint(a.Status, ": ", a.Headline, ". ", lead(a)), "held: We held this answer back. The restaurants do not add up to the district total. They sum to 9,412 orders. Punggol had 9,655. The likely reason is orders with no restaurant attached. An analyst needs to look at this before the number is safe to use.")
		if a.Sellers != nil || a.Days != nil || a.Passed != nil || a.Receipts[0].Table != nil {
			t.Error("a held answer shows figures")
		}
	})
	t.Run("other shapes", func(t *testing.T) {
		for _, c := range []struct {
			plan       plan.Plan
			head, lead string
		}{
			{planFor(t, "lookup", "completed_orders", "food", "Tampines", "2026-11-28 2026-11-29", ""), "Tampines had 5,280 completed food orders from 28 to 29 Nov", "Tampines had 5,280 completed food orders from 28 to 29 Nov."},
			{planFor(t, "lookup", "voucher_share", "food", "Tampines", lastWeek, weekBefore), "Voucher share was 21.8%, down from 22.1%", "Voucher share for food in Tampines was 21.8% last week, down from 22.1%."},
			{planFor(t, "explain", "delivery_time", "food", "Pasir Ris", "2026-11-09 2026-11-15", "2026-11-02 2026-11-08"), "Delivery time was 43 min, up from 29 min", "Delivery time for food in Pasir Ris was 43 min from 9 to 15 Nov, up from 29 min."},
			{planFor(t, "explain", "hours_online", "", "Woodlands", "2026-11-16 2026-11-22", "2026-11-09 2026-11-15"), "", ""},
			{planFor(t, "lookup", "hours_online", "", "Woodlands", "2026-11-16 2026-11-22", "2026-11-09 2026-11-15"), "Hours online were 22,580 hours, up 0.6%", "Hours online in Woodlands were 22,580 hours from 16 to 22 Nov, up 0.6% from 22,456 hours."},
			{planFor(t, "explain", "completed_orders", "", "Tampines", lastWeek, weekBefore), "", ""},
			// Three sellers with three different reasons: nothing is said of all three that is true of one.
			{planFor(t, "explain", "gross_gmv", "", "", "2026-11-16 2026-11-22", "2026-11-09 2026-11-15"), "Three sellers make up most of the rise",
				"Gross GMV for food and groceries in all districts was S$3,279,198 from 16 to 22 Nov, up 1.9% from S$3,218,690. Three sellers make up 84% of the rise. Causeway Mee Rebus’s time online rose from 16 hours to 84 hours. Basket Hub Bedok’s out-of-stock rate fell from 17.2% to 5.8%. Pantry Lane Pasir Ris’s median delivery time fell from 71 min to 46 min."},
			{planFor(t, "lookup", "out_of_stock_rate", "", "Bedok", "2026-11-09 2026-11-15", ""), "", ""},
			{planFor(t, "explain", "net_gmv", "groceries", "Tanglin", "2026-11-16 2026-11-22", "2026-11-09 2026-11-15"), "", ""},
		} {
			a := ask(t, c.plan)
			t.Logf("%s: %s / %s / %s", a.Status, a.Headline, lead(a), a.Caveat)
			if a.Services != nil {
				t.Log(table(a.Services))
			}
			if a.Status != Ready || c.head != "" && (a.Headline.String() != c.head || lead(a) != c.lead) {
				t.Errorf("want %s / %s", c.head, c.lead)
			}
			for _, r := range a.Receipts {
				if !r.Complete {
					t.Errorf("receipt %s of a finished answer is incomplete", r.ID)
				}
			}
			if (c.plan.Kind == plan.Explain) != (a.Caveat != nil) {
				t.Errorf("%s: an explanation, and only that, says what it does not prove", a.Headline)
			}
			if (a.Plan.Service == "") != (a.Services != nil) {
				t.Errorf("%s: both services must be shown apart", a.Headline)
			}
		}
	})
	t.Run("planted stories", func(t *testing.T) {
		for _, st := range set.AnswerKey() {
			day := func(start string) string {
				d, err := time.Parse(time.DateOnly, start)
				if err != nil {
					t.Fatal(err)
				}
				return start + " " + d.AddDate(0, 0, 6).Format(time.DateOnly)
			}
			a := ask(t, planFor(t, "explain", "completed_orders", string(st.Service), st.District, day(st.Week), day(st.CompareWeek)))
			t.Logf("%d. %s. %s %s", st.ID, a.Headline, lead(a), a.Caveat)
			var want []string
			for _, s := range st.Sellers {
				want = append(want, s.Name)
			}
			got := slices.Clone(a.Named)
			slices.Sort(got)
			slices.Sort(want)
			if a.Status != Ready || !slices.Equal(got, want) || string(a.Cause) != string(st.Cause) {
				t.Errorf("story %d: got %s, %v, %s; want %v, %s", st.ID, a.Status, got, a.Cause, want, st.Cause)
			}
			for _, c := range a.Checked {
				if c.Moved {
					t.Logf("   also moved: %s %s %s %s", c.Question, c.Scope, c.Before.Text, c.After.Text)
				}
			}
		}
	})
}

// checkReceipts runs every query as printed and compares it with the rows behind the answer.
func checkReceipts(t *testing.T, db *pgxpool.Pool, a *Answer) {
	t.Helper()
	w := results{}
	for _, r := range a.Receipts {
		if r.Name == "" || r.Summary == "" && metrics.Services(r.Metric) != nil || r.Filters == "" || r.Dates == "" || r.DataUpTo == "" {
			t.Errorf("receipt %s is not filled in: %+v", r.ID, r)
		}
		rows, err := db.Query(context.Background(), strings.TrimSuffix(r.SQL, ";"))
		if err != nil {
			t.Fatal(err)
		}
		d, _ := metrics.Get(r.Metric)
		res := metrics.Result{Metric: d}
		if _, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
			v, err := row.Values()
			if err != nil {
				return struct{}{}, err
			}
			out := metrics.Row{Period: fmt.Sprint(v[0])}
			fields := row.FieldDescriptions()
			if n := fields[1].Name; n == "seller" || n == "service" || n == "day" {
				switch k := v[1].(type) {
				case time.Time:
					out.Key = k.Format(time.DateOnly)
				case string:
					out.Key = k
				}
			}
			// The last column is the figure as shown; tenths are enough to compare it.
			n, err := toFloat(v[len(v)-1])
			out.Value = metrics.Value{Num: int64(math.Round(n * 10)), Den: 10}
			res.Rows = append(res.Rows, out)
			return struct{}{}, err
		}); err != nil {
			t.Fatalf("%v\n%s", err, r.SQL)
		}
		if len(res.Rows) != r.Rows {
			t.Errorf("receipt %s has %d rows, its query gives %d", r.ID, r.Rows, len(res.Rows))
		}
		w[r.ID] = newResult(res)
	}
	for _, p := range a.pieces() {
		if p.Kind != Figure || p.calc.op != value || len(p.calc.a) != 1 {
			continue
		}
		for _, row := range w[p.Receipt].Rows {
			if row.Period != p.calc.a[0].period || row.Key != p.calc.a[0].key {
				continue
			}
			unit := w[p.Receipt].Metric.Unit
			n := row.Value.Num
			if unit != metrics.Percent && unit != metrics.Minutes {
				n /= 10
			}
			if got := amount(n, unit); got != p.Text {
				t.Errorf("receipt %s: the query gives %s, the answer says %s", p.Receipt, got, p.Text)
			}
		}
	}
}

func toFloat(v any) (float64, error) {
	switch n := v.(type) {
	case int64:
		return float64(n), nil
	case float64:
		return n, nil
	case interface {
		MarshalJSON() ([]byte, error)
	}:
		b, err := n.MarshalJSON()
		if err != nil {
			return 0, err
		}
		var f float64
		return f, json.Unmarshal(b, &f)
	}
	return 0, fmt.Errorf("unexpected %T", v)
}

// A figure that does not match its rows, or a number typed into a sentence, is never shown.
func TestVerify(t *testing.T) {
	orders, _ := metrics.Get(metrics.CompletedOrders)
	fresh := func() *work {
		w := &work{ctx: context.Background(), out: &Answer{Status: Ready, Receipts: []*Receipt{{ID: "total"}}},
			results: results{"total": newResult(metrics.Result{Metric: orders, Rows: []metrics.Row{{Period: after, Value: metrics.Value{Num: 1200, Den: 1}}}})}}
		w.out.Headline = Line{w.figure("total", calc{op: value, a: at("total", after)}), text(" orders")}
		return w
	}
	for _, c := range []struct {
		name  string
		spoil func(*work)
		want  Status
	}{
		{"untouched", func(*work) {}, Ready},
		{"changed figure", func(w *work) { w.out.Headline[0].Text = "1,300" }, Held},
		{"changed result", func(w *work) { w.results["total"].at[[2]string{after, ""}] = metrics.Value{Num: 1300, Den: 1} }, Held},
		{"typed number", func(w *work) { w.out.Lead = []Line{{text("About 1,200 orders")}} }, Held},
		{"no receipt", func(w *work) { w.out.Receipts = nil }, Held},
		{"failed calculation", func(w *work) { w.figure("total", calc{op: percent, a: at("total", after), b: at("total", before)}) }, Held},
	} {
		w := fresh()
		c.spoil(w)
		if err := w.finish(); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if w.out.Status != c.want || c.want == Held && strings.Contains(w.out.Headline.String()+lead(w.out), "1,") {
			t.Errorf("%s: got %s, %q", c.name, w.out.Status, w.out.Headline)
		}
	}
}

func TestNameSellers(t *testing.T) {
	moves := map[string]int64{"a": -50, "b": -25, "c": -10, "d": -5}
	keys := []string{"a", "b", "c", "d"}
	for total, want := range map[int64]int{-60: 1, -100: 2, -113: 3, -114: 0} {
		if got := nameSellers(keys, moves, total); len(got) != want {
			t.Errorf("change of %d: got %v, want %d sellers", total, got, want)
		}
	}
}

func TestFormats(t *testing.T) {
	for _, c := range []struct {
		n    int64
		unit metrics.Unit
		want string
	}{{1234567, metrics.Orders, "1,234,567"}, {999, metrics.Orders, "999"}, {1000, metrics.Dollars, "S$1,000"}, {-1000, metrics.Dollars, "−S$1,000"},
		{121, metrics.Percent, "12.1%"}, {5, metrics.Percent, "0.5%"}, {270, metrics.Minutes, "27 min"}, {275, metrics.Minutes, "27.5 min"}, {74, metrics.Hours, "74 hours"}} {
		if got := amount(c.n, c.unit); got != c.want {
			t.Errorf("got %s, want %s", got, c.want)
		}
	}
	if ratio(-5, 10, 1) != -1 || ratio(4, 10, 1) != 0 || ratio(790, 2210, 100) != 36 {
		t.Error("rounding is not to the nearest, halves away from zero")
	}
}

// The median is taken from how many orders took each number of minutes. Postgres's own median, far
// slower over months, must say the same for every seller, also with an even number of orders or none.
func TestMedian(t *testing.T) {
	_, reader, _ := storetest.Load(t, "median_test")
	got, err := metrics.Measure(t.Context(), reader, metrics.DeliveryTime, metrics.Filter{}, []metrics.Period{{Name: "after", From: "2026-11-23", To: "2026-11-29"}}, metrics.BySeller)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := reader.Query(t.Context(), `SELECT seller, coalesce(2 * percentile_cont(0.5) WITHIN GROUP (ORDER BY delivery_minutes), -1)::bigint
		FROM completed_orders WHERE placed_at >= '2026-11-23 00:00+08' AND placed_at < '2026-11-30 00:00+08' GROUP BY seller ORDER BY seller`)
	if err != nil {
		t.Fatal(err)
	}
	halves := 0
	i := 0
	for ; rows.Next(); i++ {
		var seller *string
		var twice int64
		if err := rows.Scan(&seller, &twice); err != nil {
			t.Fatal(err)
		}
		want := metrics.Row{Period: "after", Value: metrics.Value{Num: twice, Den: 2}}
		if seller != nil {
			want.Key = *seller
		}
		if twice == -1 {
			want.Value = metrics.Value{}
		}
		if i >= len(got.Rows) || got.Rows[i] != want {
			t.Fatalf("row %d: want %+v", i, want)
		}
		halves += int(twice & 1)
	}
	if rows.Err() != nil || i != len(got.Rows) || i < 1000 || halves == 0 {
		t.Errorf("compared %d of %d sellers, %d with half a minute: %v", i, len(got.Rows), halves, rows.Err())
	}
}
