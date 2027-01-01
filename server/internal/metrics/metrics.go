// Package metrics is the only place a metric is defined.
package metrics

import "strings"

// ID names a metric. A plan may use only these.
type ID string

const (
	CompletedOrders ID = "completed_orders"
	GrossGMV        ID = "gross_gmv"
	NetGMV          ID = "net_gmv"
	VoucherShare    ID = "voucher_share"
	DeliveryTime    ID = "delivery_time"
	HoursOnline     ID = "hours_online"
	OutOfStockRate  ID = "out_of_stock_rate"
)

// Parts of net GMV. They are measured the same way but are not metrics anyone can ask for.
const (
	voucherValue ID = "voucher_value"
	refundValue  ID = "refund_value"
)

// NetParts are what net GMV is made of: the first less the others.
var NetParts = []ID{GrossGMV, voucherValue, refundValue}

// Service is the kind of delivery.
type Service string

const (
	Food      Service = "food"
	Groceries Service = "groceries"
)

// Unit is what a metric counts in.
type Unit string

const (
	Orders  Unit = "orders"
	Dollars Unit = "dollars"
	Percent Unit = "percent"
	Minutes Unit = "minutes"
	Hours   Unit = "hours"
)

// Rule is one line of a definition.
type Rule struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Definition is a metric, in words and in SQL.
type Definition struct {
	ID       ID        `json:"id"`
	Name     string    `json:"name"`
	Counts   string    `json:"counts"`
	Owner    string    `json:"owner"`
	Summary  string    `json:"summary"`
	Rules    []Rule    `json:"rules"`
	Services []Service `json:"services"`
	Unit     Unit      `json:"unit"`
	// Adds is true when the sellers' values add up to the district's.
	Adds bool `json:"-"`

	view, source string // the view's SQL and its name
	values       string // what to select: the value, and for a share the whole it is a part of
	shown        string // the figure as an answer shows it, when that is not the value itself
	median       bool   // values reads how many orders took each number of minutes, which is far faster than sorting every order
}

const (
	refundedLater = "Still counted. Refunds change net GMV only."
	cancelled     = "Cancelled orders and test orders"
	splitsOrders  = "Service (food or groceries), district, restaurant or shop, day"
)

// list is in the order of the metrics page.
var list = []Definition{
	{ID: CompletedOrders, Name: "Completed orders", Counts: "Orders delivered to the customer", Owner: "Operations",
		Summary: "Orders delivered to the customer, counted on the day they were placed, Singapore time.",
		Rules: []Rule{{"Included", "Delivery and pick-up orders that reached the customer"}, {"Left out", cancelled},
			{"Refunded later", refundedLater}, {"Can be split by", splitsOrders}},
		Services: []Service{Food, Groceries}, Unit: Orders, Adds: true,
		view: completedOrders, source: "completed_orders", values: "count(*) AS orders"},
	{ID: GrossGMV, Name: "Gross GMV", Counts: "Item value before vouchers and refunds", Owner: "Marketing",
		Summary: "The value of the items in completed orders, before vouchers and refunds.",
		Rules: []Rule{{"Included", "Every item at the price shown to the customer"}, {"Left out", cancelled + ", and delivery fees"},
			{"Refunded later", refundedLater}, {"Can be split by", splitsOrders}},
		Services: []Service{Food, Groceries}, Unit: Dollars, Adds: true,
		view: completedOrders, source: "completed_orders", values: "sum(item_cents) AS cents", shown: "round(sum(item_cents) / 100.0) AS dollars"},
	{ID: NetGMV, Name: "Net GMV", Counts: "Item value after vouchers and refunds", Owner: "Finance",
		Summary: "The value of the items in completed orders, less vouchers and refunds.",
		Rules: []Rule{{"Included", "Item value, less the voucher used and any refund"}, {"Left out", cancelled + ", and delivery fees"},
			{"Refunded later", "Taken off the day the order was placed, not the day of the refund"}, {"Can be split by", splitsOrders}},
		Services: []Service{Food, Groceries}, Unit: Dollars, Adds: true,
		view: completedOrders, source: "completed_orders", values: "sum(item_cents - voucher_cents - refund_cents) AS cents",
		shown: "round(sum(item_cents - voucher_cents - refund_cents) / 100.0) AS dollars"},
	{ID: VoucherShare, Name: "Voucher share", Counts: "Completed orders that used a voucher", Owner: "Marketing",
		Summary: "Completed orders that used a voucher, as a share of all completed orders.",
		Rules: []Rule{{"Included", "Any voucher, whatever its value"}, {"Left out", cancelled},
			{"Refunded later", refundedLater}, {"Can be split by", splitsOrders}},
		Services: []Service{Food, Groceries}, Unit: Percent,
		view: completedOrders, source: "completed_orders", values: "count(*) FILTER (WHERE voucher_cents > 0) AS with_voucher, count(*) AS orders",
		shown: "round(100.0 * count(*) FILTER (WHERE voucher_cents > 0) / count(*), 1) AS percent"},
	{ID: DeliveryTime, Name: "Delivery time", Counts: "Median minutes from order to door", Owner: "Operations",
		Summary: "The middle value of the minutes from placing an order to delivery: half were faster, half were slower.",
		Rules: []Rule{{"Included", "Completed orders brought to the customer"}, {"Left out", "Pick-up orders, cancelled orders and test orders"},
			{"Refunded later", refundedLater}, {"Can be split by", splitsOrders}},
		Services: []Service{Food, Groceries}, Unit: Minutes,
		view: completedOrders, source: "completed_orders", values: "(avg(delivery_minutes) FILTER (WHERE total / 2 BETWEEN up_to - orders AND up_to))::float8 AS minutes", median: true},
	{ID: HoursOnline, Name: "Hours online", Counts: "Time a restaurant was accepting orders", Owner: "Operations",
		Summary: "Time a restaurant was open in the app and accepting orders.",
		Rules: []Rule{{"Included", "Every restaurant, added up over the days asked about"}, {"Left out", "Grocery shops, which have no opening hours in the data"},
			{"Can be split by", "District, restaurant, day"}},
		Services: []Service{Food}, Unit: Hours, Adds: true,
		view: restaurantHours, source: "restaurant_hours", values: "sum(minutes) AS minutes", shown: "round(sum(minutes) / 60.0) AS hours"},
	{ID: OutOfStockRate, Name: "Out-of-stock rate", Counts: "Products a grocery shop had run out of, checked daily", Owner: "Groceries",
		Summary: "Products a shop had run out of, as a share of its daily stock checks.",
		Rules: []Rule{{"Included", "One check per product, shop and day"}, {"Left out", "Restaurants, which have no stock in the data"},
			{"Can be split by", "District, shop, day"}},
		Services: []Service{Groceries}, Unit: Percent,
		view: shopStock, source: "shop_stock", values: "count(*) FILTER (WHERE out_of_stock) AS out_of_stock, count(*) AS checks",
		shown: "round(100.0 * count(*) FILTER (WHERE out_of_stock) / count(*), 1) AS percent"},
}

var parts = []Definition{
	{ID: voucherValue, Name: "Vouchers", Unit: Dollars, Adds: true, source: "completed_orders",
		values: "sum(voucher_cents) AS cents", shown: "round(sum(voucher_cents) / 100.0) AS dollars"},
	{ID: refundValue, Name: "Refunds", Unit: Dollars, Adds: true, source: "completed_orders",
		values: "sum(refund_cents) AS cents", shown: "round(sum(refund_cents) / 100.0) AS dollars"},
}

// All returns the metrics anyone can ask for.
func All() []Definition { return list }

// Get finds a metric, or a part of net GMV.
func Get(id ID) (Definition, bool) {
	for _, l := range [][]Definition{list, parts} {
		for _, d := range l {
			if d.ID == id {
				return d, true
			}
		}
	}
	return Definition{}, false
}

// Services returns the services that have data for a metric, or nothing if the metric is unknown.
func Services(id ID) []Service {
	d, _ := Get(id)
	return d.Services
}

// Code is the definition as the query builder uses it.
func (d Definition) Code() string {
	with := ""
	if d.median {
		with = "WITH "
	}
	return d.view + "\n\n" + with + d.query("", d.source) + ";"
}

// query measures the rows of from, divided by keys. For a median it starts with parts of a WITH.
func (d Definition) query(keys, from string) string {
	each, grouped := "", ""
	if keys != "" {
		each, grouped = keys+",\n  ", "\nGROUP BY "+keys+"\nORDER BY "+keys
	}
	if !d.median {
		return "SELECT " + each + d.selection() + "\nFROM " + from + grouped
	}
	first, within := "", ""
	if keys != "" {
		first, within = keys+", ", "PARTITION BY "+keys
	}
	return "counted AS (\n  SELECT " + first + "delivery_minutes, count(delivery_minutes) AS orders\n  FROM " + strings.ReplaceAll(from, "\n", "\n  ") +
		"\n  GROUP BY " + first + "delivery_minutes\n), ranked AS (\n  SELECT *, sum(orders) OVER (" + strings.TrimSpace(within+" ORDER BY delivery_minutes") +
		") AS up_to, sum(orders) OVER (" + within + ") AS total\n  FROM counted\n)\nSELECT " + each + d.selection() + "\nFROM ranked" + grouped
}

func (d Definition) selection() string {
	if d.shown == "" {
		return d.values
	}
	return d.values + ",\n  " + d.shown
}
