package answer

import (
	"slices"

	"unpack/internal/metrics"
	"unpack/internal/plan"
)

// How far something must move to count as a cause.
const (
	hoursPercent    = 20  // of the hours before
	sharePoints     = 50  // tenths of a point
	deliveryMinutes = 50  // tenths of a minute
	totalPercent    = 5   // of the orders or dollars before
	offlinePercent  = 50  // a smaller fall in hours is not called "offline"
	backPercent     = 100 // nor a smaller rise "back online"
)

// cause is something that moved the way that fits the change. sellers are those it holds for,
// one by one; without any it holds for the whole district.
type cause struct {
	id      Cause
	receipt string
	sellers []string
	metric  metrics.ID
}

// reason is a likely cause to look for.
type reason struct {
	metric             metrics.ID
	receipt, topic     string
	ifFall, ifRise     string // the question, for a fall and for a rise in orders
	scope              string
	with               int64 // 1 when it moves the same way as orders, -1 when the other way
	causeDown, causeUp Cause // by the way the reason itself moved
}

// causes measures the likely reasons for each named seller or, when nobody is named, for the
// whole district. Those that fit come back; the rest are listed as checked.
func (w *work) causes(named []string, direction int64) ([]cause, error) {
	if direction == 0 {
		return nil, nil
	}
	var found []cause
	for _, r := range []reason{
		{metrics.HoursOnline, "hours", "hours online", "Were " + w.noun(2) + " open for less time?", "Were " + w.noun(2) + " open for more time?", "Hours online, ", 1, Offline, BackOnline},
		{metrics.OutOfStockRate, "stock", "products out of stock", "Were more products out of stock?", "Were fewer products out of stock?", "Out-of-stock rate, ", -1, BackInStock, OutOfStock},
		{metrics.DeliveryTime, "delivery", "delivery time", "Was delivery slower?", "Was delivery faster?", "Median delivery time, ", -1, FastDelivery, SlowDelivery},
		{metrics.VoucherShare, "vouchers", "voucher use", "Were there fewer vouchers?", "Were there more vouchers?", "Orders using a voucher, ", 1, VoucherEnded, VoucherStarted},
	} {
		area := w.filter()
		if services := metrics.Services(r.metric); len(services) == 1 { // hours and stock
			if w.plan.Service != "" && w.plan.Service != services[0] || w.metric.ID == r.metric {
				continue
			}
			area.Service = services[0]
		}
		as := func(moved int64) Cause { return pick(moved > 0, r.causeUp, r.causeDown) }
		if len(named) > 0 {
			receipt, who := "seller_"+r.receipt, area
			who.Sellers = named
			if err := w.measure(receipt, r.metric, who, w.periods(), metrics.BySeller); err != nil {
				return nil, err
			}
			fits := map[Cause][]string{}
			for _, k := range named {
				switch moved := w.moved(receipt, k); {
				case len(metrics.Services(r.metric)) == 1 && w.isNew(receipt, k):
					fits[NewSeller] = append(fits[NewSeller], k)
				case moved == direction*r.with:
					fits[as(moved)] = append(fits[as(moved)], k)
				}
			}
			for _, id := range []Cause{NewSeller, as(direction * r.with)} {
				if len(fits[id]) > 0 {
					found = append(found, cause{id, receipt, fits[id], r.metric})
				}
			}
			if len(fits) > 0 {
				continue
			}
		}
		if err := w.measure(r.receipt, r.metric, area, w.periods(), metrics.Total); err != nil {
			return nil, err
		}
		moved := w.moved(r.receipt)
		if len(named) == 0 && moved == direction*r.with {
			found = append(found, cause{as(moved), r.receipt, nil, r.metric})
			continue
		}
		w.checked(r.topic, pick(direction > 0, r.ifRise, r.ifFall), Line{text(r.scope), w.areaPiece()}, r.receipt, moved != 0)
	}
	return found, w.neighbours(direction)
}

// isNew is true for a seller with no orders before, and no hours or stock checks before either.
// One that was only offline has hours, of zero.
func (w *work) isNew(receipt, seller string) bool {
	rows := map[string]bool{}
	for _, r := range w.results[receipt].Rows {
		if r.Key == seller {
			rows[r.Period] = true
		}
	}
	return rows[after] && !rows[before] && w.num(at("sellers", before, seller)) == 0
}

// moved says which way a measure went, or 0 when it barely changed or cannot be compared.
func (w *work) moved(receipt string, keys ...string) int64 {
	a, unit, errA := w.results.sum(at(receipt, after, keys...))
	b, _, errB := w.results.sum(at(receipt, before, keys...))
	if errA != nil || errB != nil {
		return 0
	}
	d := rounded(a, unit) - rounded(b, unit)
	least := int64(sharePoints)
	switch unit {
	case metrics.Minutes:
		least = deliveryMinutes
	case metrics.Orders, metrics.Dollars:
		least = max(1, rounded(b, unit)*totalPercent/100)
	case metrics.Hours:
		d, least = a.Num-b.Num, max(1, b.Num*hoursPercent/100)
	}
	switch {
	case d >= least:
		return 1
	case d <= -least:
		return -1
	}
	return 0
}

// checked lists a reason that does not explain the change. A reason without data is left out.
func (w *work) checked(topic, question string, scope Line, receipt string, moved bool, keys ...string) {
	a, b := at(receipt, after, keys...), at(receipt, before, keys...)
	for _, side := range [][]ref{a, b} {
		if _, _, err := w.results.sum(side); err != nil {
			return
		}
	}
	w.out.Checked = append(w.out.Checked, Checked{Topic: topic, Question: question, Scope: scope, Moved: moved,
		Before: w.figure(receipt, calc{op: value, a: b}), After: w.figure(receipt, calc{op: value, a: a}),
		Change: w.figure(receipt, calc{op: change, a: a, b: b})})
}

// nextDoor lists the districts that border the one asked about: those with complete data for the
// dates, those with some complete days, and those without any.
func (w *work) nextDoor() (whole, partly, none []string) {
	for _, d := range plan.Neighbours[w.plan.District] {
		if !slices.ContainsFunc(w.feeds, func(f metrics.Feed) bool { return f.District == d }) {
			continue // the small set has only some districts
		}
		switch c := w.cut([]string{d}, w.periods()); {
		case c == nil:
			whole = append(whole, d)
		case c.days > 0:
			partly = append(partly, d)
		default:
			none = append(none, d)
		}
	}
	return whole, partly, none
}

// neighbours compares the districts next door. When one is late, only the days it has are compared,
// for all of them and for the district itself.
func (w *work) neighbours(direction int64) error {
	use, partly, skipped := w.nextDoor()
	use = append(use, partly...)
	slices.Sort(use)
	if len(use) == 0 {
		return nil
	}
	periods, short := w.periods(), w.cut(use, w.periods())
	if short != nil {
		periods = short.kept
	}
	const receipt = "neighbours"
	if err := w.measure(receipt, metrics.CompletedOrders, metrics.Filter{Service: w.plan.Service, Districts: use}, periods, metrics.Total); err != nil {
		return err
	}
	a, b := w.num(at(receipt, after)), w.num(at(receipt, before))
	if b == 0 {
		return nil
	}
	own := map[string][]ref{after: at("total", after), before: at("total", before)}
	if short != nil {
		w.out.Receipts[len(w.out.Receipts)-1].LeftOut = short.receipt()
		for _, p := range periods {
			own[p.Name] = nil
			for day := p.From; day <= p.To; day = addDays(day, 1) {
				own[p.Name] = append(own[p.Name], at("days", p.Name, day)...)
			}
		}
	}
	ownAfter, ownBefore := w.num(own[after]), w.num(own[before])
	// Half of the district's own percentage, in the same direction.
	moved := ownBefore != 0 && 2*(a-b)*direction*ownBefore >= (ownAfter-ownBefore)*direction*b
	scope := Line{text("Completed " + w.serviceWord() + "orders, ")}
	scope = append(scope, names(use)...)
	if short != nil {
		scope = append(append(scope, text(", "), date(weekdays(periods[len(periods)-1])), text(". ")), short.title()...)
		scope = append(append(scope, text(": ")), short.stops()...)
		if ownBefore != 0 && ownAfter != ownBefore && w.metric.ID == metrics.CompletedOrders {
			scope = append(scope, text(" "), name(w.plan.District), text(pick(ownAfter > ownBefore, " rose ", " fell ")),
				w.figure("days", calc{op: percent, a: own[after], b: own[before]}), text(" on the same "+short.dayWord()+"."))
		}
	} else {
		scope = append(scope, text("."))
	}
	if len(skipped) > 0 {
		scope = append(append(append(scope, text(" Left out, with incomplete data: ")), names(skipped)...), text("."))
	}
	question := "Were nearby districts down too?"
	if direction > 0 {
		question = "Were nearby districts up too?"
	}
	w.out.Checked = append(w.out.Checked, Checked{Topic: "orders in the neighbouring districts", Question: question, Scope: scope, Moved: moved,
		Before: w.figure(receipt, calc{op: value, a: at(receipt, before)}), After: w.figure(receipt, calc{op: value, a: at(receipt, after)}),
		Change: w.figure(receipt, calc{op: signed, a: at(receipt, after), b: at(receipt, before)})})
	return nil
}
