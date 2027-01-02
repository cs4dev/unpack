package answer

import (
	"strings"
	"time"

	"unpack/internal/metrics"
	"unpack/internal/plan"
)

func parse(day string) time.Time {
	t, _ := time.Parse(time.DateOnly, day) // checked by plan.Parse
	return t
}

func longDay(day string) string { return parse(day).Format("Mon 2 Jan") }

// span writes "23 to 29 Nov", with months and year only where they are needed.
func span(from, to string, year bool) string {
	a, b := parse(from), parse(to)
	end := "2 Jan"
	if year {
		end += " 2006"
	}
	switch {
	case from == to:
		return b.Format("Mon " + end)
	case a.Month() == b.Month():
		return a.Format("2") + " to " + b.Format(end)
	default:
		return a.Format("2 Jan") + " to " + b.Format(end)
	}
}

func describePeriods(periods []metrics.Period) string {
	last := periods[len(periods)-1]
	out := span(last.From, last.To, true)
	if len(periods) > 1 {
		out += ", against " + span(periods[0].From, periods[0].To, true)
	}
	return out
}

func describe(f metrics.Filter) string {
	out := "Service is " + string(f.Service) + "."
	if f.Service == "" {
		out = "Food and groceries."
	}
	switch len(f.Districts) {
	case 0:
		out += " All districts."
	case 1:
		out += " District is " + f.Districts[0] + "."
	default:
		out += " Districts are " + strings.Join(f.Districts, ", ") + "."
	}
	if len(f.Sellers) > 0 {
		out += " Only " + strings.Join(f.Sellers, ", ") + "."
	}
	return out
}

// lastMinute writes a feed's end. A feed that ends at midnight covers the day before.
func lastMinute(until time.Time) string {
	t := until.In(singapore)
	if t.Hour() == 0 && t.Minute() == 0 {
		t = t.Add(-time.Minute)
	}
	return t.Format("Mon 2 Jan 2006, 15:04")
}

// when writes the dates asked about. The demo date is Mon 30 Nov 2026 (SPEC §3).
func (w *work) when() Line {
	d := *w.plan.Dates
	switch {
	case w.short != nil:
		return Line{text(pick(d.From == d.To, " on ", " from ")), date(weekdays(metrics.Period{From: d.From, To: d.To}))}
	case d == plan.Range{From: "2026-11-23", To: "2026-11-29"}:
		return Line{text(" last week")}
	case d == plan.Range{From: "2026-11-29", To: "2026-11-29"}:
		return Line{text(" yesterday")}
	case d.From == d.To:
		return Line{text(" on "), date(longDay(d.From))}
	}
	return Line{text(" from "), date(span(d.From, d.To, false))}
}

// noun is what sellers are called for the service asked about.
func (w *work) noun(n int) string {
	word := map[metrics.Service]string{metrics.Food: "restaurant", metrics.Groceries: "shop", "": "seller"}[w.plan.Service]
	if n != 1 {
		word += "s"
	}
	return word
}

func (w *work) serviceWord() string {
	return map[metrics.Service]string{metrics.Food: "food ", metrics.Groceries: "grocery "}[w.plan.Service]
}

func (w *work) wholeName() string {
	if w.plan.District == "" {
		return "overall"
	}
	return "district"
}

func (w *work) areaPiece() Piece {
	if w.plan.District == "" {
		return text("all districts")
	}
	return name(w.plan.District)
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func names(list []string) Line {
	var out Line
	for i, n := range list {
		switch {
		case i > 0 && i == len(list)-1:
			out = append(out, text(" and "))
		case i > 0:
			out = append(out, text(", "))
		}
		out = append(out, name(n))
	}
	return out
}

func pick[T any](yes bool, a, b T) T {
	if yes {
		return a
	}
	return b
}

var words = []string{"no", "one", "two", "three"}

// what names the thing measured after its value: "16,210 completed food orders".
func (w *work) what() string {
	if w.metric.Unit == metrics.Orders {
		return " completed " + w.serviceWord() + "orders"
	}
	return ""
}

func (w *work) was() string { return pick(w.metric.Unit == metrics.Hours, " were ", " was ") }

// firstSentence gives the value, and the change when there is a comparison.
func (w *work) firstSentence() Line {
	now := w.figure("total", calc{op: value, a: at("total", after)})
	var l Line
	if w.metric.Unit == metrics.Orders {
		l = Line{pick(w.plan.District == "", text("All districts together"), name(w.plan.District)), text(" had "), now, text(w.what())}
	} else {
		service := " for " + pick(w.plan.Service == "", "food and groceries", string(w.plan.Service))
		if len(w.metric.Services) == 1 {
			service = ""
		}
		l = Line{text(w.metric.Name + service + " in "), w.areaPiece(), text(w.was()), now}
	}
	return append(append(append(l, w.when()...), w.changeWords()...), text("."))
}

// changeWords writes ", down 12.0% from 18,420".
func (w *work) changeWords() Line {
	if w.plan.Compare == nil {
		return nil
	}
	a, b := at("total", after), at("total", before)
	was := w.figure("total", calc{op: value, a: b})
	now, old, unit := w.shown(a), w.shown(b), w.metric.Unit
	if now == old {
		return Line{text(", the same as before")}
	}
	word := pick(now > old, "up", "down")
	if unit == metrics.Percent || unit == metrics.Minutes || w.num(b) == 0 {
		return append(Line{text(", " + word + " from "), was}, w.sameDays()...)
	}
	return append(Line{text(", " + word + " "), w.figure("total", calc{op: percent, a: a, b: b}), text(" from "), was}, w.sameDays()...)
}

// sameDays says what a shortened period is compared with.
func (w *work) sameDays() Line {
	switch {
	case w.short == nil:
		return nil
	case addDays(w.plan.Compare.From, 7) == w.plan.Dates.From:
		return Line{text(" on the same " + w.short.dayWord() + " the week before")}
	}
	return Line{text(" ("), date(span(w.plan.Compare.From, w.plan.Compare.To, false)), text(")")}
}

// shown is a value rounded as it is displayed.
func (w *work) shown(refs []ref) int64 {
	v, unit, err := w.results.sum(refs)
	if err != nil {
		return 0
	}
	return rounded(v, unit)
}

// writePlain is for a lookup, and for a change in a ratio, which has no parts to name.
func (w *work) writePlain() {
	first := w.firstSentence()
	w.out.Lead = []Line{first}
	if w.metric.Unit == metrics.Orders {
		w.out.Headline = first[:len(first)-1]
		if a, b := at("total", after), at("total", before); w.short != nil && w.plan.Compare != nil && w.num(b) != 0 && w.num(a) != w.num(b) {
			all := w.plan.District == ""
			w.out.Headline = Line{pick(all, text("All districts together"), name(w.plan.District)), text(pick(all, " are ", " is ") + pick(w.num(a) > w.num(b), "up ", "down ")),
				w.figure("total", calc{op: percent, a: a, b: b}), text(" over the " + w.short.howMany() + "complete " + w.short.dayWord())}
		}
	} else {
		w.out.Headline = Line{text(w.metric.Name + w.was()), w.figure("total", calc{op: value, a: at("total", after)})}
		if c := w.changeWords(); len(c) > 1 {
			w.out.Headline = append(w.out.Headline, c[:2]...) // ", down 11.4%" or ", up from 27 min"
		}
	}
	if w.plan.Kind == plan.Explain {
		w.out.Caveat = Line{text("This is not a sum of its " + w.noun(2) + ", so Unpack cannot split the change between them. The data does not say why it changed.")}
	}
}

func (w *work) writeExplanation(keys, named []string, direction int64, found []cause) {
	w.out.Lead = []Line{w.firstSentence()}
	if direction == 0 {
		w.out.Cause = SpreadEvenly
		w.out.Headline = Line{text("The total did not change")}
		w.out.Caveat = Line{text("Individual " + w.noun(2) + " may still have gone up or down. The data does not say why.")}
		return
	}
	rise := direction > 0
	fall := pick(rise, "rise", "fall")
	total := []([]ref){at("total", after), at("total", before)}
	moved := func(list []string) (a, b []ref) { return at("sellers", after, list...), at("sellers", before, list...) }

	w.out.Cause = pick(len(named) > 0, NotFound, SpreadEvenly)
	if len(found) > 0 {
		w.out.Cause = found[0].id
	}
	if len(named) == 0 {
		top := keys[:min(mostNamed, len(keys))]
		a, b := moved(top)
		w.out.Headline = Line{text("The " + pick(rise, "rise", "drop") + " is spread across many " + w.noun(2))}
		if len(top) == mostNamed {
			w.out.Lead = append(w.out.Lead, Line{text("The three " + w.noun(2) + " that " + pick(rise, "gained", "lost") + " most make up only "),
				w.figure("sellers", calc{op: share, a: a, b: b, c: total[0], d: total[1]}), text(" of the " + fall + ".")})
		}
	} else {
		a, b := moved(named)
		many := len(named) > 1
		kind, tail := "", ""
		if len(found) > 0 && len(found[0].sellers) == len(named) { // said of all only if true of each
			kind, tail = w.describeSellers(found[0])
		}
		who := capital(words[len(named)]) + " " + kind + w.noun(len(named)) + tail
		subject := pick(many, Line{text(capital(words[len(named)]) + " " + w.noun(len(named)))}, Line{name(named[0])})
		own := w.num(a) - w.num(b)
		whole := w.num(total[0]) - w.num(total[1])
		unit := pick(w.metric.Unit == metrics.Orders, " orders", "")
		if own*direction > whole*direction {
			// More than the whole change: the others went the other way.
			w.out.Headline = Line{text(who + " " + pick(rise, "gained", "lost") + " more than the " + pick(w.plan.District == "", "whole area", "district") + " did")}
			l := append(subject, text(pick(rise, " gained ", " lost ")), w.figure("sellers", calc{op: size, a: a, b: b}), text(unit))
			if rest := keys[len(named):]; len(rest) > 0 {
				ra, rb := moved(rest)
				l = append(l, text(", while the other "+w.noun(len(rest))+pick(len(rest) > 1, " together", "")+pick(rise, " lost ", " gained ")), w.figure("sellers", calc{op: size, a: ra, b: rb}))
			}
			w.out.Lead = append(w.out.Lead, append(l, text(".")))
		} else {
			w.out.Headline = Line{text(who + pick(many, " make", " makes") + " up most of the " + pick(rise, "rise", "drop"))}
			w.out.Lead = append(w.out.Lead, append(subject, text(pick(many, " make", " makes")+" up "),
				w.figure("sellers", calc{op: share, a: a, b: b, c: total[0], d: total[1]}), text(" of the "+fall+".")))
		}
	}
	for _, c := range found {
		w.out.Lead = append(w.out.Lead, w.evidence(c, len(named))...)
	}
	sellers := 0
	if len(found) > 0 {
		sellers = len(found[0].sellers)
	}
	w.out.Caveat = w.caveat(rise, sellers)
	for _, c := range found {
		if c.id != w.out.Cause { // no single sentence fits different causes
			w.out.Caveat = Line{text("These things happened together. The data does not say which caused the others, or why.")}
		}
	}
}

// describeSellers adds "new" or "that went offline" when it holds for every one of them.
func (w *work) describeSellers(c cause) (kind, tail string) {
	if c.id == NewSeller {
		return "new ", ""
	}
	if c.metric != metrics.HoursOnline {
		return "", ""
	}
	for _, k := range c.sellers {
		was, now := w.num(at(c.receipt, before, k)), w.num(at(c.receipt, after, k))
		if c.id == Offline && (was-now)*100 < was*offlinePercent || c.id == BackOnline && (now-was)*100 < was*backPercent {
			return "", ""
		}
	}
	return "", pick(c.id == Offline, " that went offline", " that came back online")
}

// evidence writes how a cause moved. Medians and shares of several sellers get a sentence each.
func (w *work) evidence(c cause, named int) []Line {
	groups := [][]string{c.sellers}
	if c.metric != metrics.HoursOnline && c.id != NewSeller && len(c.sellers) > 1 {
		groups = nil
		for _, k := range c.sellers {
			groups = append(groups, []string{k})
		}
	}
	var out []Line
	for _, g := range groups {
		all := len(g) == named
		if c.id == NewSeller {
			who := pick(all, Line{text(pick(named == 1, "It", "They"))}, names(g))
			out = append(out, append(who, text(" had no orders and no "+pick(c.metric == metrics.HoursOnline, "opening hours", "stock checks")+" in the period before.")))
			continue
		}
		var l Line
		switch {
		case named == 0:
			l = Line{text(pick(w.plan.District == "", "The overall ", "The district’s "))}
		case all:
			l = Line{text(pick(named == 1, "Its ", "Their "))}
		default:
			l = append(names(g), text("’s "))
		}
		what := map[metrics.ID]string{metrics.HoursOnline: "time online", metrics.OutOfStockRate: "out-of-stock rate",
			metrics.DeliveryTime: "median delivery time", metrics.VoucherShare: "share of orders with a voucher"}[c.metric]
		a, b := at(c.receipt, after, g...), at(c.receipt, before, g...)
		out = append(out, append(l, text(what+pick(w.shown(a) > w.shown(b), " rose", " fell")+" from "),
			w.figure(c.receipt, calc{op: value, a: b}), text(" to "), w.figure(c.receipt, calc{op: value, a: a}), text(".")))
	}
	return out
}

// caveat says what the data does not prove.
func (w *work) caveat(rise bool, sellers int) Line {
	moved := pick(rise, "rose", "fell")
	thing := pick(w.metric.Unit == metrics.Orders, "Orders", w.metric.Name)
	who := pick(sellers == 1, "the "+w.noun(1), "the "+w.noun(2))
	s := ""
	switch w.out.Cause {
	case Offline:
		s = "The drop and the offline hours happened together. The data does not say why " + who + " went offline."
	case BackOnline:
		s = "The rise and the longer hours happened together. The data does not say why " + who + " had been offline."
	case NewSeller:
		s = "The data does not show whether its customers came from other " + w.noun(2) + " or are new."
	case OutOfStock:
		in := pick(w.plan.Dates.To == parse(w.plan.Dates.From).AddDate(0, 0, 6).Format(time.DateOnly), "week", "period")
		s = thing + " " + moved + " in the " + in + pick(sellers == 1, " the shop", " shops") + " ran out of more products. The data does not say which came first, or why."
	case BackInStock:
		s = thing + " " + moved + " in the same period as more products were in stock. The data does not say which came first, or why."
	case VoucherEnded, VoucherStarted:
		s = thing + " and voucher use " + moved + " together. The data does not show that one caused the other."
	case SlowDelivery, FastDelivery:
		s = thing + " " + moved + " while deliveries got " + pick(w.out.Cause == SlowDelivery, "slower", "faster") + ". The data does not say which came first, or why."
	case NotFound:
		s = "Nothing that Unpack measures moved with it. The data does not say why it happened."
	default:
		s = "No single reason stands out. Weather and local events are not in the data, so they were not checked."
	}
	if w.out.Cause == NewSeller && sellers > 1 {
		s = strings.Replace(s, "its", "their", 1)
	}
	return Line{text(s)}
}

// late answers a question about dates that are not complete, without a figure for them.
func (w *work) late(feed metrics.Feed) error {
	w.out.Status = Late
	stop := feed.CompleteUntil.In(singapore)
	last := stop.Truncate(0).AddDate(0, 0, -1).Format(time.DateOnly)
	what := "These dates are"
	switch words := w.when().String(); words {
	case " yesterday", " last week":
		what = capital(words[1:]) + " is"
	}
	w.out.Headline = Line{text(what + " not complete yet")}
	if err := w.measure("last_day", w.metric.ID, w.filter(), []metrics.Period{{Name: after, From: last, To: last}}, metrics.Total); err != nil {
		return err
	}
	w.out.Receipts[0].Complete = false
	w.out.Lead = []Line{
		{name(feed.District), text(" data stops at "), date(stop.Format("15:04")), text(" on "), date(stop.Format("Mon 2 Jan")),
			text(". " + pick(w.metric.Adds, "A count now would look like a drop that did not happen.", "A figure now would leave out part of the period."))},
		{text("The last complete day is "), date(longDay(last)), text(": "), w.figure("last_day", calc{op: value, a: at("last_day", after)}),
			text(pick(w.metric.Unit == metrics.Orders, w.what(), "") + ".")},
	}
	return w.finish()
}

func (w *work) hold(reason Line) {
	w.out.Status, w.out.Headline = Held, Line{text("We held this answer back")}
	w.out.Lead = []Line{reason, {text("An analyst needs to look at this before the number is safe to use.")}}
	// Nothing calculated so far may be shown as an answer.
	w.out.Services, w.out.MadeOf, w.out.Sellers, w.out.Days, w.out.Checked = nil, nil, nil, nil, nil
	w.out.Caveat, w.out.Passed, w.out.Named, w.out.Cause, w.out.Marker = nil, nil, nil, "", nil
	for _, r := range w.out.Receipts {
		r.Working, r.Table = nil, nil
	}
}

// holdParts holds back an answer whose parts do not add up, and shows both totals.
func (w *work) holdParts(what, receipt, period string, keys []string) {
	gap := w.num(at("total", period)) - w.num(at(receipt, period, keys...))
	orders := pick(w.metric.Unit == metrics.Orders, " orders", "")
	w.hold(Line{text(what + " They sum to "),
		w.figure(receipt, calc{op: value, a: at(receipt, period, keys...)}), text(orders + ". "),
		pick(w.plan.District == "", text("All districts together"), name(w.plan.District)), text(" had "),
		w.figure("total", calc{op: value, a: at("total", period)}), text(".")})
	for _, r := range w.results[receipt].Rows {
		if r.Period == period && r.Key == "" && r.Value.Num == gap {
			w.out.Lead = append(w.out.Lead[:1], Line{text("The likely reason is orders with no " + w.noun(1) + " attached. An analyst needs to look at this before the number is safe to use.")})
		}
	}
}
