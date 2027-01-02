// Package answer turns a plan into an answer whose every figure can be traced to a query, or into
// no figure at all (SPEC §4.3 to §4.6).
package answer

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"unpack/internal/metrics"
	"unpack/internal/plan"
)

// Status says whether there is an answer.
type Status string

const (
	Ready Status = "ready"
	Late  Status = "late" // the dates are not complete
	Held  Status = "held" // a check failed
)

// Cause is what moved together with the orders.
type Cause string

const (
	Offline        Cause = "seller_offline"
	BackOnline     Cause = "seller_back_online"
	NewSeller      Cause = "new_seller"
	OutOfStock     Cause = "out_of_stock"
	BackInStock    Cause = "back_in_stock"
	VoucherEnded   Cause = "voucher_ended"
	VoucherStarted Cause = "voucher_started"
	SlowDelivery   Cause = "slow_delivery"
	FastDelivery   Cause = "fast_delivery"
	SpreadEvenly   Cause = "spread_evenly"
	NotFound       Cause = "not_found" // sellers are named, but nothing measured moved with them
)

// Answer is everything a screen needs. Figures are finished text; nothing is calculated later.
type Answer struct {
	Status   Status    `json:"status"`
	Plan     plan.Plan `json:"plan"`
	Headline Line      `json:"headline"`
	Lead     []Line    `json:"lead"`
	// Caveat is what the data does not prove. Every explanation has one.
	Caveat   Line       `json:"caveat,omitempty"`
	Days     []Day      `json:"days,omitempty"`
	Marker   *Marker    `json:"marker,omitempty"`
	Sellers  *Table     `json:"sellers,omitempty"`
	Services *Table     `json:"services,omitempty"`
	MadeOf   *Table     `json:"made_of,omitempty"`
	Checked  []Checked  `json:"checked,omitempty"`
	Cause    Cause      `json:"cause,omitempty"`
	Named    []string   `json:"named,omitempty"`
	Passed   []string   `json:"passed"`
	Receipts []*Receipt `json:"receipts"`
	LeftOut  *LeftOut   `json:"left_out,omitempty"`
}

// Day is one point of the chart.
type Day struct {
	Period string `json:"period"`
	Day    string `json:"day"`
	Value  Piece  `json:"value"`
}

// Table shows what a total is made of. The last row is the total.
type Table struct {
	Rows []TableRow `json:"rows"`
}

// TableRow is one part, before and after. Before and Change are empty without a comparison.
type TableRow struct {
	Name   Line   `json:"name"`
	Before *Piece `json:"before,omitempty"`
	After  Piece  `json:"after"`
	Change *Piece `json:"change,omitempty"`
}

// Checked is another possible reason, with its numbers.
type Checked struct {
	Topic    string `json:"topic"`
	Question string `json:"question"`
	Scope    Line   `json:"scope"`
	Before   Piece  `json:"before"`
	After    Piece  `json:"after"`
	Change   Piece  `json:"change"`
	Moved    bool   `json:"moved"`
}

// Receipt is the evidence behind figures.
type Receipt struct {
	ID       string     `json:"id"`
	Metric   metrics.ID `json:"metric"`
	Name     string     `json:"name"`
	Summary  string     `json:"summary"`
	Filters  string     `json:"filters"`
	Dates    string     `json:"dates"`
	DataUpTo string     `json:"data_up_to"`
	LeftOut  string     `json:"left_out,omitempty"`
	Complete bool       `json:"complete"`
	Rows     int        `json:"rows"`
	SQL      string     `json:"sql"`
	Working  []Working  `json:"working,omitempty"`
	Table    *Table     `json:"table,omitempty"`
}

// Singapore has had no clock changes since 1982.
var singapore = time.FixedZone("SGT", 8*60*60)

const before, after = "before", "after"

// Beginner starts a transaction.
type Beginner interface {
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}

// Step is a part of the work that is done.
type Step string

const (
	Measured Step = "measured"
	Split    Step = "split"
)

// Answerer answers plans through the reading user. Step, if set, hears about progress.
type Answerer struct {
	DB   Beginner
	Step func(Step)
}

// work is one answer being made.
type work struct {
	ctx     context.Context
	db      metrics.Querier
	plan    plan.Plan
	metric  metrics.Definition
	feeds   []metrics.Feed
	results results
	out     *Answer
	short   *cut  // set when days at the end are left out; plan then has the days that count
	err     error // the first failure while writing figures
	step    func(Step)
}

// Answer measures, checks and writes. The plan must come from plan.Parse.
func (a Answerer) Answer(ctx context.Context, p plan.Plan) (*Answer, error) {
	w, done, err := a.start(ctx, p)
	if err != nil {
		return nil, err
	}
	defer done()
	if err := w.run(); err != nil {
		return nil, err
	}
	return w.out, nil
}

// start opens one snapshot for all queries. Call done at the end.
func (a Answerer) start(ctx context.Context, p plan.Plan) (w *work, done func(), err error) {
	if p.Kind != plan.Lookup && p.Kind != plan.Explain {
		return nil, nil, fmt.Errorf("a %q plan has nothing to measure", p.Kind)
	}
	def, ok := metrics.Get(p.Metric)
	if !ok || p.Dates == nil {
		return nil, nil, errors.New("the plan has no metric or no dates")
	}
	if len(def.Services) == 1 {
		p.Service = def.Services[0]
	}
	// One snapshot for all queries, so loading new data halfway cannot mix two sets.
	tx, err := a.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, fmt.Errorf("start reading: %w", err)
	}
	done = func() { _ = tx.Rollback(context.WithoutCancel(ctx)) } // nothing was written
	w = &work{ctx: ctx, db: tx, plan: p, metric: def, results: results{}, out: &Answer{Status: Ready, Plan: p}, step: a.Step}
	if w.step == nil {
		w.step = func(Step) {}
	}
	if w.feeds, err = metrics.Feeds(ctx, tx); err != nil {
		done()
		return nil, nil, err
	}
	if p.District != "" && !slices.ContainsFunc(w.feeds, func(f metrics.Feed) bool { return f.District == p.District }) {
		done()
		return nil, nil, fmt.Errorf("%s is not in the loaded data", p.District)
	}
	if c := w.cut(w.districts(), w.periods()); c != nil && c.days > 0 {
		w.short, w.out.LeftOut = c, c.leftOut(p.District == "")
		now := c.kept[len(c.kept)-1]
		w.plan.Dates = &plan.Range{From: now.From, To: now.To}
		if len(c.kept) > 1 {
			w.plan.Compare = &plan.Range{From: c.kept[0].From, To: c.kept[0].To}
		}
	}
	return w, done, nil
}

func (w *work) run() error {
	if feed, late := w.firstLate(w.districts(), w.periods()); late {
		return w.late(feed)
	}
	if err := w.measure("total", w.metric.ID, w.filter(), w.periods(), metrics.Total); err != nil {
		return err
	}
	if err := w.measure("days", w.metric.ID, w.filter(), w.periods(), metrics.ByDay); err != nil {
		return err
	}
	if missing := w.missingDay(); missing != "" {
		w.hold(Line{text("Data for "), date(longDay(missing)), text(" is missing, so the totals would be too low.")})
		return w.finish()
	}
	w.out.Passed = append(w.out.Passed, pick(w.short == nil, "Every day asked about is complete", "Every day counted is complete"))
	w.step(Measured)
	for _, step := range []func() (held bool, err error){w.byService, w.madeOf, w.explain} {
		if held, err := step(); err != nil {
			return err
		} else if held {
			return w.finish()
		}
	}
	return w.finish()
}

func (w *work) filter() metrics.Filter {
	f := metrics.Filter{Service: w.plan.Service}
	if w.plan.District != "" {
		f.Districts = []string{w.plan.District}
	}
	return f
}

func (w *work) periods() []metrics.Period {
	out := []metrics.Period{{Name: after, From: w.plan.Dates.From, To: w.plan.Dates.To}}
	if c := w.plan.Compare; c != nil {
		out = append([]metrics.Period{{Name: before, From: c.From, To: c.To}}, out...)
	}
	return out
}

// districts is every district the question covers.
func (w *work) districts() []string {
	if w.plan.District != "" {
		return []string{w.plan.District}
	}
	var out []string
	for _, f := range w.feeds {
		out = append(out, f.District)
	}
	return out
}

// endOf is the moment a day ends.
func endOf(day string) time.Time {
	t, _ := time.ParseInLocation(time.DateOnly, day, singapore) // checked by plan.Parse
	return t.AddDate(0, 0, 1)
}

// firstLate finds the district whose data stops earliest, if that is before the periods end.
func (w *work) firstLate(districts []string, periods []metrics.Period) (metrics.Feed, bool) {
	var found metrics.Feed
	for _, f := range w.feeds {
		if !slices.Contains(districts, f.District) {
			continue
		}
		for _, p := range periods {
			if f.CompleteUntil.Before(endOf(p.To)) && (found.District == "" || f.CompleteUntil.Before(found.CompleteUntil)) {
				found = f
			}
		}
	}
	return found, found.District != ""
}

// measure runs a query and keeps its receipt.
func (w *work) measure(id string, metric metrics.ID, f metrics.Filter, periods []metrics.Period, split metrics.Split) error {
	res, err := metrics.Measure(w.ctx, w.db, metric, f, periods, split)
	if err != nil {
		return err
	}
	w.results[id] = newResult(res)
	covered := f.Districts
	if len(covered) == 0 {
		covered = w.districts()
	}
	until := time.Time{}
	for _, feed := range w.feeds {
		if slices.Contains(covered, feed.District) && (until.IsZero() || feed.CompleteUntil.Before(until)) {
			until = feed.CompleteUntil
		}
	}
	_, late := w.firstLate(covered, periods)
	w.out.Receipts = append(w.out.Receipts, &Receipt{ID: id, Metric: res.Metric.ID, Name: res.Metric.Name, Summary: res.Metric.Summary,
		Filters: describe(f), Dates: describePeriods(periods), DataUpTo: lastMinute(until), Complete: !late, Rows: len(res.Rows), SQL: res.SQL})
	if w.short != nil {
		w.out.Receipts[len(w.out.Receipts)-1].LeftOut = w.short.receipt()
	}
	return nil
}

// figure works out a calculation and links it to its receipt.
func (w *work) figure(receipt string, c calc) Piece {
	s, err := w.results.write(c)
	if err != nil && w.err == nil {
		w.err = fmt.Errorf("figure from %q: %w", receipt, err)
	}
	return Piece{Kind: Figure, Text: s, Receipt: receipt, calc: c}
}

func at(receipt, period string, keys ...string) []ref {
	if len(keys) == 0 {
		return []ref{{receipt, period, ""}}
	}
	out := make([]ref, len(keys))
	for i, k := range keys {
		out[i] = ref{receipt, period, k}
	}
	return out
}

// num is the exact sum of some rows, for decisions. Figures are written from the same rows.
func (w *work) num(refs []ref) int64 {
	v, _, err := w.results.sum(refs)
	if err != nil {
		return 0
	}
	return v.Num
}

// row makes a table row from one receipt.
func (w *work) row(label Line, receipt string, keys ...string) TableRow {
	a := at(receipt, after, keys...)
	r := TableRow{Name: label, After: w.figure(receipt, calc{op: value, a: a})}
	if w.plan.Compare != nil {
		b := at(receipt, before, keys...)
		was, diff := w.figure(receipt, calc{op: value, a: b}), w.figure(receipt, calc{op: change, a: a, b: b})
		r.Before, r.Change = &was, &diff
	}
	return r
}

// byService splits an answer that covers both services (SPEC §4.7).
func (w *work) byService() (held bool, err error) {
	if w.plan.Service != "" {
		return false, nil
	}
	if err := w.measure("services", w.metric.ID, w.filter(), w.periods(), metrics.ByService); err != nil {
		return false, err
	}
	food, groceries := string(metrics.Food), string(metrics.Groceries)
	w.out.Services = &Table{Rows: []TableRow{
		w.row(Line{text("Food")}, "services", food), w.row(Line{text("Groceries")}, "services", groceries), w.row(Line{text("Both")}, "total")}}
	if w.metric.Adds {
		for _, p := range w.periods() {
			if w.num(at("services", p.Name, food, groceries)) != w.num(at("total", p.Name)) {
				w.holdParts("The two services do not add up to the total.", "services", p.Name, []string{food, groceries})
				return true, nil
			}
		}
		w.out.Passed = append(w.out.Passed, "Food and groceries add up to the total")
	}
	return false, nil
}

// madeOf shows gross GMV, vouchers and refunds under net GMV.
func (w *work) madeOf() (held bool, err error) {
	if w.metric.ID != metrics.NetGMV {
		return false, nil
	}
	t := &Table{}
	sums := map[string]int64{}
	for i, id := range metrics.NetParts {
		receipt := string(id)
		if err := w.measure(receipt, id, w.filter(), w.periods(), metrics.Total); err != nil {
			return false, err
		}
		r := w.row(Line{text(w.results[receipt].Metric.Name)}, receipt)
		for _, p := range w.periods() {
			part := w.num(at(receipt, p.Name))
			if i > 0 {
				part = -part
			}
			sums[p.Name] += part
		}
		if i > 0 {
			r.After = w.figure(receipt, calc{op: negative, a: at(receipt, after)})
			if r.Before != nil {
				was := w.figure(receipt, calc{op: negative, a: at(receipt, before)})
				diff := w.figure(receipt, calc{op: change, a: at(receipt, before), b: at(receipt, after)})
				r.Before, r.Change = &was, &diff
			}
		}
		t.Rows = append(t.Rows, r)
	}
	t.Rows = append(t.Rows, w.row(Line{text("Net GMV")}, "total"))
	w.out.MadeOf = t
	for _, p := range w.periods() {
		if sums[p.Name] != w.num(at("total", p.Name)) {
			w.hold(Line{text("Gross GMV less vouchers and refunds does not equal net GMV.")})
			return true, nil
		}
	}
	w.out.Passed = append(w.out.Passed, "Gross GMV less vouchers and refunds equals net GMV")
	return false, nil
}

// sellers returns the split by seller, biggest move in the direction of the total first.
func (w *work) sellers() (keys []string, moves map[string]int64) {
	moves = map[string]int64{}
	for _, r := range w.results["sellers"].Rows {
		if r.Key == "" {
			continue
		}
		if _, seen := moves[r.Key]; !seen {
			keys = append(keys, r.Key)
		}
		if r.Period == after {
			moves[r.Key] += r.Value.Num
		} else {
			moves[r.Key] -= r.Value.Num
		}
	}
	direction := w.direction()
	slices.SortFunc(keys, func(x, y string) int {
		if d := direction * (moves[y] - moves[x]); d != 0 {
			return int(d)
		}
		return strings.Compare(x, y)
	})
	return keys, moves
}

// direction is 1 for a rise, -1 for a fall and 0 for no change.
func (w *work) direction() int64 {
	d := w.num(at("total", after)) - w.num(at("total", before))
	switch {
	case d > 0:
		return 1
	case d < 0:
		return -1
	}
	return 0
}

// An answer names at most three sellers, and only if they make up this much of the change (SPEC §4.4).
const mostNamed, enoughPercent = 3, 75

func nameSellers(keys []string, moves map[string]int64, total int64) []string {
	if total < 0 {
		total = -total
	}
	sum := int64(0)
	for i, k := range keys[:min(mostNamed, len(keys))] {
		sum += max(moves[k], -moves[k])
		if total != 0 && sum*100 >= total*enoughPercent {
			return keys[:i+1]
		}
	}
	return nil
}

func (w *work) explain() (held bool, err error) {
	if w.plan.Kind != plan.Explain || !w.metric.Adds {
		w.writePlain()
		if w.short != nil && w.plan.Compare != nil {
			w.chart() // shows which day is missing
		}
		return false, nil
	}
	if err := w.measure("sellers", w.metric.ID, w.filter(), w.periods(), metrics.BySeller); err != nil {
		return false, err
	}
	keys, moves := w.sellers()
	for _, p := range []string{after, before} {
		if w.num(at("sellers", p, keys...)) != w.num(at("total", p)) {
			w.holdParts("The "+w.noun(2)+" do not add up to the "+w.wholeName()+" total.", "sellers", p, keys)
			return true, nil
		}
	}
	w.out.Passed = append(w.out.Passed, capital(w.noun(2))+" add up to the "+w.wholeName()+" total")

	direction := w.direction()
	var named []string
	if direction != 0 {
		same := keys // only sellers that moved the same way as the total, which come first
		if i := slices.IndexFunc(keys, func(k string) bool { return moves[k]*direction <= 0 }); i >= 0 {
			same = keys[:i]
		}
		named = nameSellers(same, moves, w.num(at("total", after))-w.num(at("total", before)))
	}
	w.out.Named = named
	w.step(Split)
	w.sellerTable(keys, named)
	w.chart()
	found, err := w.causes(named, direction)
	if err != nil {
		return false, err
	}
	w.writeExplanation(keys, named, direction, found)
	if w.out.Cause == Offline && len(found[0].sellers) == len(named) {
		return false, w.markOffline(named)
	}
	return false, nil
}

// sellerTable lists the named sellers, or the three largest moves, then everyone else together.
func (w *work) sellerTable(keys, named []string) {
	show := len(named)
	if show == 0 {
		show = min(mostNamed, len(keys))
	}
	if len(keys) <= 5 {
		show = len(keys)
	}
	t := &Table{}
	for _, k := range keys[:show] {
		t.Rows = append(t.Rows, w.row(Line{name(k)}, "sellers", k))
	}
	if rest := keys[show:]; len(rest) > 0 {
		label := Line{w.figure("sellers", calc{op: count, a: at("sellers", after, rest...)}), text(" other " + w.noun(len(rest)))}
		t.Rows = append(t.Rows, w.row(label, "sellers", rest...))
	}
	total := Line{text("All districts")}
	if w.plan.District != "" {
		total = Line{name(w.plan.District)}
	}
	t.Rows = append(t.Rows, w.row(total, "total"))
	w.out.Sellers = t
}

// chart lists every day's value.
func (w *work) chart() {
	for _, p := range []string{before, after} {
		for _, r := range w.results["days"].Rows {
			if r.Period == p {
				w.out.Days = append(w.out.Days, Day{p, r.Key, w.figure("days", calc{op: value, a: at("days", p, r.Key)})})
			}
		}
	}
}
