// Package sample makes the sample data. Every seller, order and figure in it is made up.
//
// It uses whole numbers only: processors round floating point differently, and the data must be
// identical everywhere. The web server must not import this package, because it holds the answer key.
package sample

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"time"

	"unpack/internal/metrics"
)

// Fingerprint identifies the small set's rows. A change to the generator changes it, and a
// loaded set with another fingerprint is out of date. TestFingerprint prints the new value.
const Fingerprint = "bc9d09bdc30a2136"

// Singapore has had no clock changes since 1982.
var singapore = time.FixedZone("SGT", 8*60*60)

var (
	firstDay = time.Date(2026, 6, 1, 0, 0, 0, 0, singapore)
	// today is the demo date, Mon 30 Nov 2026. Data stops as it starts.
	today = firstDay.AddDate(0, 0, 7*weeks)
)

// Bedok's feed stops at this hour on the last day.
const lateDistrict, lateHour = "Bedok", 18

const products = 600

// Public holidays, including days off in lieu.
var holidays = []string{"2026-06-01", "2026-08-09", "2026-08-10", "2026-11-08", "2026-11-09"}

// Order is one order. Money is in cents.
type Order struct {
	ID                     int
	Service                metrics.Service
	SellerID               int // 0 when the order has no seller
	District               string
	PlacedAt               time.Time
	Cancelled, Test        bool
	Item, Voucher, Refund  int
	RefundedAt             time.Time // zero when nothing was refunded
	Minutes                int       // 0 for pick-up and cancelled orders
	usesVoucher, hasRefund bool
}

// Hours is a restaurant's time online on one day.
type Hours struct {
	SellerID int
	Day      time.Time
	Minutes  int
}

// StockCheck is one product in one shop on one day.
type StockCheck struct {
	SellerID, Product int
	Day               time.Time
	OutOfStock        bool
}

// Feed is the time up to which a district's data is complete.
type Feed struct {
	District      string
	CompleteUntil time.Time
}

// Set is the small or the full set.
type Set struct {
	Name      string
	firstWeek int
	areas     []*area
}

// New prepares a set, "small" or "full". Both hold the same rows where they overlap.
func New(name string) (*Set, error) {
	if name != "small" && name != "full" {
		return nil, fmt.Errorf("unknown set %q: use small or full", name)
	}
	var all []*area
	for _, d := range districts {
		for _, v := range []struct {
			service               metrics.Service
			last, change, sellers int
		}{{metrics.Food, d.food, d.foodChange, d.restaurants}, {metrics.Groceries, d.groceries, d.groceriesChange, d.shops}} {
			all = append(all, newArea(len(all), v.service, d.name, v.last, v.change, v.sellers))
		}
	}
	if err := makeSellers(all); err != nil {
		return nil, err
	}
	s := &Set{Name: name, areas: all}
	if name == "small" {
		s.firstWeek = w2Nov
		s.areas = slices.DeleteFunc(all, func(a *area) bool { return !slices.Contains(smallDistricts, a.district) })
	}
	return s, nil
}

func newArea(index int, service metrics.Service, district string, last, change, sellers int) *area {
	a := planned[areaKey{service, district}]
	a.index, a.service, a.district, a.sellerCount = index, service, district, sellers
	pinned := a.weeks
	a.weeks = map[int]areaWeek{w16Nov: {total: (last*1000 + (1000+change)/2) / (1000 + change)}, w23Nov: {total: last}}
	for w, p := range pinned {
		a.weeks[w] = p
	}
	r := stream("area", string(service), district)
	or := func(v *int, usual int) {
		if *v == 0 {
			*v = usual
		}
	}
	or(&a.base, a.weeks[w16Nov].total)
	or(&a.basket, 92+r.IntN(18))
	if service == metrics.Food {
		or(&a.voucher, 200+r.IntN(40))
		or(&a.minutes, 25+r.IntN(7))
	} else {
		or(&a.voucher, 160+r.IntN(40))
		or(&a.minutes, 38+r.IntN(10))
	}
	return &a
}

// stream returns random numbers that depend only on the names given.
func stream(names ...string) *rand.Rand {
	h := fnv.New64a()
	for _, n := range names {
		_, _ = h.Write([]byte(n + "\n")) // never fails
	}
	return rand.New(rand.NewPCG(20261130, h.Sum64()))
}

func (a *area) stream(purpose string, week int) *rand.Rand {
	return stream(purpose, string(a.service), a.district, weekStart(week))
}

// dayWeights is how a week's orders fall on its days, in about 1,000 parts.
func (a *area) dayWeights(w int) (out [7]int) {
	usual := [7]int{125, 124, 128, 131, 157, 171, 164}
	if a.service == metrics.Groceries {
		usual = [7]int{130, 125, 125, 130, 140, 180, 170}
	}
	for d := range out {
		day := firstDay.AddDate(0, 0, 7*w+d)
		out[d] = usual[d]
		if slices.Contains(holidays, day.Format(time.DateOnly)) {
			out[d] = usual[6] * 105 / 100
		}
		if day.Day() >= 25 && day.Day() <= 28 { // payday
			out[d] = out[d] * 104 / 100
		}
		if a.closesAt(w, d) < 24 { // just over half of a day's orders come before 18:00
			out[d] = out[d] * 56 / 100
		}
	}
	return out
}

// closesAt is the hour a day's data ends.
func (a *area) closesAt(w, d int) int {
	if a.district == lateDistrict && w == weeks-1 && d == 6 {
		return lateHour
	}
	return 24
}

// total is the area's completed orders in a week.
func (a *area) total(w int) int {
	if p := a.weeks[w]; p.total != 0 {
		return p.total
	}
	parts := 0
	for _, v := range a.dayWeights(w) {
		parts += v
	}
	grown := a.base * (1000 - 5*(w16Nov-w)) / 1000
	noise := 985 + a.stream("total", w).IntN(31)
	return grown * parts / 1000 * noise / 1000
}

func (a *area) days(w int) ([7]int, error) {
	if p := a.weeks[w]; p.days != [7]int{} {
		return p.days, nil
	}
	weights, r := a.dayWeights(w), a.stream("days", w)
	for d := range weights {
		weights[d] = weights[d] * (980 + r.IntN(41))
	}
	return split(a.total(w), weights)
}

func (a *area) fixedOrders(f *fixedSeller, w int) int {
	if p, ok := f.weeks[w]; ok {
		return p.orders
	}
	return f.base * a.total(w) / a.base
}

func (f *fixedSeller) hours(w int) (out [7]int) {
	if w < f.opens {
		return out
	}
	if p := f.weeks[w]; p.hours != nil {
		return *p.hours
	}
	for d := range out {
		out[d] = f.close - f.open
	}
	return out
}

func first(values ...int) int { return cmp.Or(values...) }

func (a *area) voucherShare(w int, f *fixedSeller) int {
	if f != nil && f.weeks[w].voucher != 0 {
		return f.weeks[w].voucher
	}
	return first(a.weeks[w].voucher, a.voucher)
}

func (a *area) medianMinutes(w int, f *fixedSeller) int {
	if f != nil && f.weeks[w].minutes != 0 {
		return f.weeks[w].minutes
	}
	return first(a.weeks[w].minutes, a.minutes)
}

// split shares total by weight. The parts always add up to it.
func split(total int, weights [7]int) (out [7]int, err error) {
	sum := 0
	for _, v := range weights {
		sum += v
	}
	if sum == 0 {
		if total != 0 {
			return out, fmt.Errorf("%d orders on days without opening hours", total)
		}
		return out, nil
	}
	left := total
	for d, v := range weights {
		out[d] = total * v / sum
		left -= out[d]
	}
	for d := 0; left > 0; d = (d + 1) % 7 {
		if weights[d] > 0 {
			out[d]++
			left--
		}
	}
	return out, nil
}

type window struct{ open, close int }

// windows is when each seller was online, by position in a.sellers and by day. Orders and hours
// online both come from it, so they always agree.
func (a *area) windows(w int) [][7]window {
	out, r := make([][7]window, len(a.sellers)), a.stream("windows", w)
	for i, s := range a.sellers {
		for d := range 7 {
			n := s.close - s.open
			if s.plan != nil {
				n = s.plan.hours(w)[d]
			} else if r.IntN(10) == 0 {
				n-- // closed an hour early
			}
			out[i][d] = window{s.open, max(s.open, min(s.open+n, a.closesAt(w, d)))}
		}
	}
	return out
}

// Orders placed in each hour, in parts of the day.
var hourWeights = map[metrics.Service][24]int{
	metrics.Food:      {6, 3, 2, 1, 1, 1, 3, 10, 18, 20, 28, 70, 100, 75, 40, 32, 34, 60, 105, 110, 80, 50, 28, 14},
	metrics.Groceries: {0, 0, 0, 0, 0, 0, 0, 0, 40, 70, 90, 80, 55, 50, 50, 60, 70, 90, 100, 95, 70, 40, 0, 0},
}

func (a *area) placedAt(r *rand.Rand, w, d int, in window) time.Time {
	day := firstDay.AddDate(0, 0, 7*w+d)
	if in == (window{0, 24}) && r.IntN(40) == 0 { // right before or right after midnight
		second := r.IntN(600)
		if second >= 300 {
			second += 24*3600 - 600
		}
		return day.Add(time.Duration(second) * time.Second)
	}
	hours := hourWeights[a.service]
	sum := 0
	for _, v := range hours[in.open:in.close] {
		sum += v
	}
	n, hour := r.IntN(sum), in.open
	for n >= hours[hour] {
		n -= hours[hour]
		hour++
	}
	return day.Add(time.Duration(hour*3600+r.IntN(3600)) * time.Second)
}

// counter says yes to an exact share of its calls.
type counter int

// halfway makes a count round to the nearest whole number instead of down.
const halfway counter = 500

func (c *counter) next(perThousand int) bool {
	*c += counter(perThousand)
	if *c < 1000 {
		return false
	}
	*c -= 1000
	return true
}

// orders makes one week of one area, in the order they were placed each day.
func (a *area) orders(w int) ([]Order, error) {
	r, open, pin := a.stream("orders", w), a.windows(w), a.weeks[w]
	days, err := a.days(w)
	if err != nil {
		return nil, fmt.Errorf("share out days: %w", err)
	}
	var out []Order
	var refunds, pickups counter
	districtVouchers := halfway
	add := func(seller, d int, in window, f *fixedSeller, vouchers *counter) {
		o := Order{Service: a.service, District: a.district, PlacedAt: a.placedAt(r, w, d, in)}
		if seller >= 0 {
			o.SellerID = a.sellers[seller].ID
		}
		if a.service == metrics.Food {
			o.Item = (800 + r.IntN(1650) + r.IntN(1650)) * a.basket / 100
		} else {
			o.Item = (1500 + 2*r.IntN(3700)) * a.basket / 100
		}
		if o.usesVoucher = vouchers.next(a.voucherShare(w, f)); o.usesVoucher {
			o.Voucher = min(500+r.IntN(770), o.Item-100)
		}
		if o.hasRefund = refunds.next(18); o.hasRefund {
			paid := o.Item - o.Voucher
			o.Refund = max(100, paid*(40+r.IntN(61))/100)
		}
		if !pickups.next(60) {
			o.Minutes = a.medianMinutes(w, f) + r.IntN(13) - r.IntN(13)
			if r.IntN(50) == 0 {
				o.Minutes += 10 + r.IntN(25)
			}
		}
		out = append(out, o)
	}

	rest := days
	position := 0
	for i := range a.fixed {
		f := &a.fixed[i]
		weights := days
		for d, h := range f.hours(w) {
			weights[d] *= h
		}
		byDay, err := split(a.fixedOrders(f, w), weights)
		if err != nil {
			return nil, fmt.Errorf("%s in the week of %s: %w", f.name, weekStart(w), err)
		}
		seller := -1
		if f.name != "" {
			seller = position
			position++
		}
		vouchers := &districtVouchers
		if f.weeks[w].voucher != 0 {
			own := halfway
			vouchers = &own
		}
		for d, n := range byDay {
			in := window{f.open, f.close}
			if seller >= 0 {
				in = open[seller][d]
			}
			rest[d] -= n
			for range n {
				add(seller, d, in, f, vouchers)
			}
		}
	}

	// Everyone else, by weight.
	ordinary := a.sellers[position:]
	upTo, sum := make([]int, len(ordinary)), 0
	for i, s := range ordinary {
		sum += s.weight
		upTo[i] = sum
	}
	for d, n := range rest {
		if n < 0 || n > 0 && sum == 0 {
			return nil, fmt.Errorf("%s %s, week of %s, day %d: %d orders left for other sellers", a.district, a.service, weekStart(w), d, n)
		}
		for range n {
			i, _ := slices.BinarySearch(upTo, r.IntN(sum)+1)
			add(position+i, d, open[position+i][d], nil, &districtVouchers)
		}
	}

	if err := pinMoney(out, pin); err != nil {
		return nil, fmt.Errorf("%s in the week of %s: %w", a.district, weekStart(w), err)
	}
	completed := len(out)
	for i := range completed*3/100 + completed*2/1000 {
		o := out[r.IntN(completed)] // same seller, near the same time, so the seller was open
		o.Voucher, o.Refund, o.hasRefund = 0, 0, false
		hour := o.PlacedAt.Truncate(time.Hour)
		o.PlacedAt = hour.Add(time.Duration(r.IntN(3600)) * time.Second)
		if i < completed*3/100 {
			o.Cancelled, o.Minutes = true, 0
		} else {
			o.Test = true
		}
		out = append(out, o)
	}

	// Ties keep the order they were made in, so numbering is the same on every run.
	slices.SortStableFunc(out, func(x, y Order) int { return x.PlacedAt.Compare(y.PlacedAt) })
	n, last := 0, -1
	for i := range out {
		o := &out[i]
		d := int(o.PlacedAt.Sub(firstDay) / (24 * time.Hour))
		if d != last {
			n, last = 0, d
		}
		o.ID = (a.index*1000+d)*10000 + n
		n++
		if o.hasRefund {
			// From an hour to six days later, but known by the morning of the demo date.
			most := min(6*24*time.Hour, today.Add(8*time.Hour).Sub(o.PlacedAt))
			o.RefundedAt = o.PlacedAt.Add(time.Hour + time.Duration(r.IntN(int((most-time.Hour)/time.Second)))*time.Second)
		}
	}
	return out, nil
}

// pinMoney moves the week's item, voucher and refund values to the totals in the plan.
func pinMoney(orders []Order, p areaWeek) error {
	if p.items == 0 {
		return nil
	}
	all := func(*Order) bool { return true }
	return cmp.Or(
		settle(orders, p.items, all, func(o *Order) (*int, int, int) { return &o.Item, 600, 20000 }),
		settle(orders, p.vouchers, func(o *Order) bool { return o.usesVoucher }, func(o *Order) (*int, int, int) { return &o.Voucher, 100, o.Item - 200 }),
		settle(orders, p.refunds, func(o *Order) bool { return o.hasRefund }, func(o *Order) (*int, int, int) { return &o.Refund, 100, o.Item - o.Voucher }),
	)
}

// settle changes values evenly, each within its own limits, until they add up to target.
func settle(orders []Order, target int, use func(*Order) bool, value func(*Order) (v *int, lowest, highest int)) error {
	var picked []*Order
	for i := range orders {
		if use(&orders[i]) {
			picked = append(picked, &orders[i])
		}
	}
	left := target
	for _, o := range picked {
		v, lo, hi := value(o)
		*v = max(lo, min(*v, hi))
		left -= *v
	}
	for left != 0 {
		step := left / max(1, len(picked))
		if step == 0 {
			step = left / max(left, -left)
		}
		moved := false
		for _, o := range picked {
			if left == 0 {
				break
			}
			v, lo, hi := value(o)
			was := *v
			*v = max(lo, min(was+step, hi))
			left -= *v - was
			moved = moved || *v != was
		}
		if !moved {
			return fmt.Errorf("cannot reach a total of %d cents", target)
		}
	}
	return nil
}

func (a *area) hoursOnline(w int) []Hours {
	if a.service != metrics.Food {
		return nil
	}
	var out []Hours
	open := a.windows(w)
	for d := range 7 {
		for i, s := range a.sellers {
			if s.plan == nil || w >= s.plan.opens {
				out = append(out, Hours{s.ID, utcDay(w, d), 60 * (open[i][d].close - open[i][d].open)})
			}
		}
	}
	return out
}

func (a *area) stockChecks(w int) ([]StockCheck, error) {
	if a.service != metrics.Groceries {
		return nil, nil
	}
	r := a.stream("stock", w)
	var out []StockCheck
	for _, s := range a.sellers {
		if s.plan != nil && w < s.plan.opens {
			continue
		}
		gone := products * 7 * (40 + r.IntN(30)) / 1000
		if s.plan != nil {
			gone = first(s.plan.weeks[w].outOfStock, gone)
		}
		byDay, err := split(gone, [7]int{1, 1, 1, 1, 1, 1, 1})
		if err != nil {
			return nil, err
		}
		for d, n := range byDay {
			for i, p := range r.Perm(products) {
				out = append(out, StockCheck{s.ID, p + 1, utcDay(w, d), i < n})
			}
		}
	}
	return out, nil
}

// utcDay is a calendar day for a date column, where the time zone must not move it.
func utcDay(w, d int) time.Time { return time.Date(2026, 6, 1+7*w+d, 0, 0, 0, 0, time.UTC) }

// Sellers returns the set's sellers.
func (s *Set) Sellers() []Seller {
	var out []Seller
	for _, a := range s.areas {
		out = append(out, a.sellers...)
	}
	return out
}

// Feeds returns how far each district's data goes.
func (s *Set) Feeds() []Feed {
	var out []Feed
	for _, a := range s.areas {
		if a.service == metrics.Food {
			out = append(out, Feed{a.district, firstDay.AddDate(0, 0, 7*weeks-1).Add(time.Duration(a.closesAt(weeks-1, 6)) * time.Hour)})
		}
	}
	return out
}

// Chunk is one week of one service in one district.
type Chunk struct {
	Orders []Order
	Hours  []Hours
	Stock  []StockCheck
}

// Parts is how many parts the set has. Parts can be made at the same time.
func (s *Set) Parts() int { return len(s.areas) }

// Make hands each week of a part to use, oldest first.
func (s *Set) Make(part int, use func(Chunk) error) error {
	a := s.areas[part]
	for w := s.firstWeek; w < weeks; w++ {
		orders, err := a.orders(w)
		if err != nil {
			return err
		}
		stock, err := a.stockChecks(w)
		if err != nil {
			return err
		}
		if err := use(Chunk{orders, a.hoursOnline(w), stock}); err != nil {
			return err
		}
	}
	return nil
}
