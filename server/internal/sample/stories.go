package sample

import (
	"time"

	"unpack/internal/metrics"
)

// Weeks count from Mon 1 Jun 2026. The stories are in the last four.
const (
	weeks = 26
	w2Nov = iota + 21
	w9Nov
	w16Nov
	w23Nov
)

// area is one service in one district.
type area struct {
	index       int // position in the full set
	service     metrics.Service
	district    string
	sellerCount int
	base        int // weekly orders that earlier weeks grow towards
	weeks       map[int]areaWeek
	fixed       []fixedSeller
	shopNames   []string // names for the shops that are not fixed
	sellers     []Seller

	voucher, minutes, basket int // usual voucher share (per 1,000), median minutes, item value (%)
}

// areaWeek pins a week. Zero values mean "as usual".
type areaWeek struct {
	total            int
	days             [7]int
	voucher, minutes int
	// Totals in cents.
	items, vouchers, refunds int
}

// fixedSeller is a seller whose orders are planned. An empty name stands for orders with no seller.
type fixedSeller struct {
	name        string
	open, close int
	base        int // weekly orders when the area is at its base
	opens       int // first week in business
	weeks       map[int]sellerWeek
}

// sellerWeek pins a seller's week. hours is nil for the usual hours.
type sellerWeek struct {
	orders                       int
	hours                        *[7]int
	outOfStock, voucher, minutes int
}

type areaKey struct {
	service  metrics.Service
	district string
}

func offlineFrom(usual, day, thatDay int) *[7]int {
	var h [7]int
	for d := range h {
		switch {
		case d < day:
			h[d] = usual
		case d == day:
			h[d] = thatDay
		}
	}
	return &h
}

// planned holds the figures of the approved mockup and the planted stories.
var planned = map[areaKey]area{
	{metrics.Food, "Tampines"}: {
		basket: 100, minutes: 27,
		weeks: map[int]areaWeek{
			w16Nov: {total: 18420, days: [7]int{2310, 2280, 2350, 2420, 2890, 3150, 3020}, voucher: 221, minutes: 27,
				items: 45036900, vouchers: 3598000, refunds: 520500},
			w23Nov: {total: 16210, days: [7]int{2290, 2260, 1990, 1980, 2410, 2700, 2580}, voucher: 218, minutes: 28,
				items: 39876600, vouchers: 3124000, refunds: 491000},
		},
		fixed: []fixedSeller{
			{name: "Ah Seng Chicken Rice", open: 10, close: 22, base: 1140, weeks: map[int]sellerWeek{
				w16Nov: {orders: 1140}, w23Nov: {orders: 310, hours: offlineFrom(12, 2, 1)}}},
			{name: "Prata Corner", open: 8, close: 21, base: 905, weeks: map[int]sellerWeek{
				w16Nov: {orders: 905}, w23Nov: {orders: 265, hours: offlineFrom(13, 2, 1)}}},
			{name: "Kopi Station 2", open: 10, close: 18, base: 610, weeks: map[int]sellerWeek{
				w16Nov: {orders: 610}, w23Nov: {orders: 290, hours: offlineFrom(8, 2, 6)}}},
		},
	},
	{metrics.Groceries, "Tampines"}: {
		weeks: map[int]areaWeek{w2Nov: {total: 4070}, w9Nov: {total: 4090}},
		fixed: []fixedSeller{{name: "Daily Crate Tampines", open: 8, close: 22, base: 1370, weeks: map[int]sellerWeek{
			w2Nov: {orders: 1750, voucher: 380}, w9Nov: {orders: 1760, voucher: 380},
			w16Nov: {orders: 1370, voucher: 140}, w23Nov: {orders: 1380, voucher: 140}}}},
	},
	{metrics.Food, "Woodlands"}: {
		weeks: map[int]areaWeek{w2Nov: {total: 15040}, w9Nov: {total: 13830}},
		fixed: []fixedSeller{
			{name: "Causeway Mee Rebus", open: 9, close: 21, base: 770, weeks: map[int]sellerWeek{
				w2Nov: {orders: 780}, w9Nov: {orders: 150, hours: offlineFrom(12, 1, 4)}, w16Nov: {orders: 770}, w23Nov: {orders: 775}}},
			{name: "Seven Steps Satay", open: 12, close: 23, base: 630, weeks: map[int]sellerWeek{
				w2Nov: {orders: 640}, w9Nov: {orders: 170, hours: offlineFrom(11, 2, 2)}, w16Nov: {orders: 630}, w23Nov: {orders: 638}}},
		},
	},
	{metrics.Groceries, "Woodlands"}: {
		shopNames: []string{"Pantry Lane Marsiling"},
		fixed: []fixedSeller{
			{name: "Basket Hub Woodlands", open: 8, close: 22, base: 2140, weeks: map[int]sellerWeek{
				w16Nov: {orders: 2140, outOfStock: 256}, w23Nov: {orders: 1530, outOfStock: 815}}},
			{name: "Daily Crate Causeway", open: 8, close: 22, base: 1620, weeks: map[int]sellerWeek{
				w16Nov: {orders: 1620}, w23Nov: {orders: 1575}}},
		},
	},
	{metrics.Food, "Bedok"}: {
		weeks: map[int]areaWeek{
			w2Nov: {total: 26400, voucher: 340}, w9Nov: {total: 23760},
			// With Pasir Ris this makes 41,300 and 41,050.
			w16Nov: {total: 24147},
			// Sunday stops at 18:00.
			w23Nov: {total: 24000, days: [7]int{3330, 3290, 3360, 3420, 3790, 3870, 2940}},
		},
	},
	{metrics.Groceries, "Bedok"}: {
		weeks: map[int]areaWeek{w2Nov: {total: 3480}, w9Nov: {total: 3070}},
		fixed: []fixedSeller{{name: "Basket Hub Bedok", open: 8, close: 22, base: 1410, weeks: map[int]sellerWeek{
			w2Nov: {orders: 1420, outOfStock: 231}, w9Nov: {orders: 1040, outOfStock: 722},
			w16Nov: {orders: 1410, outOfStock: 243}, w23Nov: {orders: 1405, outOfStock: 238}}}},
	},
	{metrics.Food, "Pasir Ris"}: {
		minutes: 29,
		weeks:   map[int]areaWeek{w2Nov: {total: 17240}, w9Nov: {total: 15520, minutes: 43}},
	},
	{metrics.Groceries, "Pasir Ris"}: {
		weeks: map[int]areaWeek{w2Nov: {total: 2790}, w9Nov: {total: 2430}},
		fixed: []fixedSeller{{name: "Pantry Lane Pasir Ris", open: 8, close: 22, base: 1300, weeks: map[int]sellerWeek{
			w2Nov: {orders: 1310}, w9Nov: {orders: 970, minutes: 71}, w16Nov: {orders: 1300}, w23Nov: {orders: 1290}}}},
	},
	{metrics.Food, "Punggol"}: {
		weeks: map[int]areaWeek{w2Nov: {total: 9790}, w9Nov: {total: 9310}},
		fixed: []fixedSeller{
			{name: "Waterway Fish Soup", open: 10, close: 21, base: 560, weeks: map[int]sellerWeek{
				w2Nov: {orders: 560}, w9Nov: {orders: 90, hours: offlineFrom(11, 1, 2)},
				w16Nov: {hours: &[7]int{}}, w23Nov: {hours: &[7]int{}}}},
			{name: "Jetty Road Nasi Lemak", open: 8, close: 22, opens: w16Nov, weeks: map[int]sellerWeek{
				w16Nov: {orders: 640}, w23Nov: {orders: 700}}},
			{weeks: map[int]sellerWeek{w23Nov: {orders: 243}}, close: 24},
		},
	},
	{metrics.Groceries, "Punggol"}: {
		base:      2480,
		shopNames: []string{"Basket Hub Punggol"},
		weeks:     map[int]areaWeek{w2Nov: {total: 2480}, w9Nov: {total: 3020}},
		fixed: []fixedSeller{{name: "Corner Larder Punggol", open: 8, close: 22, opens: w9Nov, weeks: map[int]sellerWeek{
			w9Nov: {orders: 830}, w16Nov: {orders: 926}, w23Nov: {orders: 980}}}},
	},
	{metrics.Food, "Tanglin"}: {
		weeks: map[int]areaWeek{w2Nov: {total: 8690}, w9Nov: {total: 8720}},
	},
	{metrics.Groceries, "Tanglin"}: {
		base:  1490,
		weeks: map[int]areaWeek{w2Nov: {total: 1490}, w9Nov: {total: 1500}},
		fixed: []fixedSeller{{name: "Basket Hub Tanglin", open: 8, close: 22, base: 715, weeks: map[int]sellerWeek{
			w2Nov: {orders: 715, voucher: 160}, w9Nov: {orders: 720, voucher: 160},
			w16Nov: {orders: 950, voucher: 400}, w23Nov: {orders: 945, voucher: 400}}}},
	},
}

// Cause is the known explanation of a story.
type Cause string

const (
	SellerOffline  Cause = "seller_offline"
	SellerBack     Cause = "seller_back_online"
	SellerNew      Cause = "new_seller"
	OutOfStock     Cause = "out_of_stock"
	VoucherEnded   Cause = "voucher_ended"
	VoucherStarted Cause = "voucher_started"
	SlowDelivery   Cause = "slow_delivery"
	Unexplained    Cause = "spread_evenly"
)

// Evidence is the metric that moved with the orders, for the named sellers or, without any, the district.
type Evidence struct {
	Metric metrics.ID `json:"metric"`
	Unit   string     `json:"unit"`
	Before int        `json:"before"`
	After  int        `json:"after"`
}

// SellerChange is a seller's completed orders in both weeks.
type SellerChange struct {
	Name   string `json:"name"`
	Before int    `json:"before"`
	After  int    `json:"after"`
}

// Story is one planted change in completed orders, with its explanation. Sellers is empty when
// the change is spread across the district.
type Story struct {
	ID          int             `json:"id"`
	Service     metrics.Service `json:"service"`
	District    string          `json:"district"`
	Week        string          `json:"week"`
	CompareWeek string          `json:"compare_week"`
	Before      int             `json:"before"`
	After       int             `json:"after"`
	Cause       Cause           `json:"cause"`
	Sellers     []SellerChange  `json:"sellers"`
	Evidence    *Evidence       `json:"evidence"`
}

var storyList = []struct {
	areaKey
	week    int
	cause   Cause
	sellers []string
}{
	{areaKey{metrics.Food, "Tampines"}, w23Nov, SellerOffline, []string{"Ah Seng Chicken Rice", "Prata Corner", "Kopi Station 2"}},
	{areaKey{metrics.Groceries, "Woodlands"}, w23Nov, OutOfStock, []string{"Basket Hub Woodlands"}},
	{areaKey{metrics.Food, "Bedok"}, w9Nov, VoucherEnded, nil},
	{areaKey{metrics.Food, "Pasir Ris"}, w9Nov, SlowDelivery, nil},
	{areaKey{metrics.Food, "Punggol"}, w16Nov, SellerNew, []string{"Jetty Road Nasi Lemak"}},
	{areaKey{metrics.Food, "Tanglin"}, w16Nov, Unexplained, nil},
	{areaKey{metrics.Food, "Woodlands"}, w9Nov, SellerOffline, []string{"Causeway Mee Rebus", "Seven Steps Satay"}},
	{areaKey{metrics.Food, "Woodlands"}, w16Nov, SellerBack, []string{"Causeway Mee Rebus", "Seven Steps Satay"}},
	{areaKey{metrics.Food, "Punggol"}, w9Nov, SellerOffline, []string{"Waterway Fish Soup"}},
	{areaKey{metrics.Groceries, "Punggol"}, w9Nov, SellerNew, []string{"Corner Larder Punggol"}},
	{areaKey{metrics.Groceries, "Bedok"}, w9Nov, OutOfStock, []string{"Basket Hub Bedok"}},
	{areaKey{metrics.Groceries, "Tampines"}, w16Nov, VoucherEnded, []string{"Daily Crate Tampines"}},
	{areaKey{metrics.Groceries, "Pasir Ris"}, w9Nov, SlowDelivery, []string{"Pantry Lane Pasir Ris"}},
	{areaKey{metrics.Groceries, "Tanglin"}, w16Nov, VoucherStarted, []string{"Basket Hub Tanglin"}},
}

// AnswerKey lists the planted stories. Only tests and evals may read it, never the app or the AI.
func (s *Set) AnswerKey() []Story {
	var out []Story
	for i, e := range storyList {
		for _, a := range s.areas {
			if a.service != e.service || a.district != e.district {
				continue
			}
			st := Story{ID: i + 1, Service: e.service, District: e.district, Cause: e.cause,
				Week: weekStart(e.week), CompareWeek: weekStart(e.week - 1),
				Before: a.total(e.week - 1), After: a.total(e.week), Sellers: []SellerChange{}}
			var named []*fixedSeller
			for _, name := range e.sellers {
				for j := range a.fixed {
					if f := &a.fixed[j]; f.name == name {
						named = append(named, f)
						st.Sellers = append(st.Sellers, SellerChange{name, a.fixedOrders(f, e.week-1), a.fixedOrders(f, e.week)})
					}
				}
			}
			st.Evidence = a.evidence(e.cause, e.week, named)
			out = append(out, st)
		}
	}
	return out
}

func (a *area) evidence(c Cause, w int, named []*fixedSeller) *Evidence {
	measure := func(f func(week int, s *fixedSeller) int) (before, after int) {
		if named == nil {
			return f(w-1, nil), f(w, nil)
		}
		for _, s := range named {
			before += f(w-1, s)
			after += f(w, s)
		}
		return before, after
	}
	var e Evidence
	switch c {
	case SellerOffline, SellerBack:
		e.Metric, e.Unit = metrics.HoursOnline, "hours"
		e.Before, e.After = measure(func(w int, s *fixedSeller) int {
			sum := 0
			for _, h := range s.hours(w) {
				sum += h
			}
			return sum
		})
	case OutOfStock:
		e.Metric, e.Unit = metrics.OutOfStockRate, "products out of stock in 4,200 checks"
		e.Before, e.After = measure(func(w int, s *fixedSeller) int { return s.weeks[w].outOfStock })
	case VoucherEnded, VoucherStarted:
		e.Metric, e.Unit = metrics.VoucherShare, "orders with a voucher per 1,000"
		e.Before, e.After = measure(a.voucherShare)
	case SlowDelivery:
		e.Metric, e.Unit = metrics.DeliveryTime, "median minutes"
		e.Before, e.After = measure(a.medianMinutes)
	default:
		return nil
	}
	return &e
}

func weekStart(w int) string { return firstDay.AddDate(0, 0, 7*w).Format(time.DateOnly) }
