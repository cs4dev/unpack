package metrics

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Summary is the table behind the map. Loading the sample data creates it from the same view
// that answers use, so the map and the answers count the same orders.
const Summary = `CREATE TABLE orders_by_hour AS
SELECT service, district, day, extract(hour FROM placed_at AT TIME ZONE 'Asia/Singapore')::int AS hour, count(*)::int AS orders
FROM completed_orders
GROUP BY 1, 2, 3, 4;
ALTER TABLE orders_by_hour ADD PRIMARY KEY (service, day, district, hour);`

// DistrictWeek is a district's completed orders on the first Days of a week, those whose data is
// complete, and on the same days of the week before. Without Days, Orders means nothing; without
// Compared, Before means nothing.
type DistrictWeek struct {
	Feed
	Days           int
	Compared       bool
	Orders, Before int64
}

// Week counts every district's orders in the week that starts on monday, and in the week before.
func Week(ctx context.Context, db Querier, service Service, monday time.Time) ([]DistrictWeek, error) {
	rows, err := db.Query(ctx, `SELECT d.name, d.complete_until, d.days,
  count(DISTINCT o.day) FILTER (WHERE o.day >= $2::date), coalesce(sum(o.orders) FILTER (WHERE o.day >= $2::date), 0),
  count(DISTINCT o.day) FILTER (WHERE o.day < $2::date), coalesce(sum(o.orders) FILTER (WHERE o.day < $2::date), 0)
FROM (SELECT name, complete_until, least(7, greatest(0, (complete_until AT TIME ZONE 'Asia/Singapore')::date - $2::date)) AS days FROM districts) d
LEFT JOIN orders_by_hour o ON o.district = d.name AND o.service = $1 AND o.day >= $2::date - 7 AND o.day < $2::date + 7
  AND (o.day - $2::date + 7) % 7 < d.days
GROUP BY d.name, d.complete_until, d.days
ORDER BY d.name`, string(service), monday.Format(time.DateOnly))
	if err != nil {
		return nil, fmt.Errorf("read the week: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DistrictWeek, error) {
		var d DistrictWeek
		var days, daysBefore int
		err := r.Scan(&d.District, &d.CompleteUntil, &d.Days, &days, &d.Orders, &daysBefore, &d.Before)
		if days != d.Days { // a day without any order is missing, not zero
			d.Days = 0
		}
		d.Compared = d.Days > 0 && daysBefore == d.Days
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the week: %w", err)
	}
	return out, nil
}

// DistrictDay is a district's completed orders in each hour of a day, nil where data is missing.
type DistrictDay struct {
	Feed
	Hours [24]*int64
}

// Day counts every district's orders by the hour. day is the moment it starts.
func Day(ctx context.Context, db Querier, service Service, day time.Time) ([]DistrictDay, error) {
	rows, err := db.Query(ctx, `SELECT d.name, d.complete_until, o.hour, o.orders
FROM districts d
LEFT JOIN orders_by_hour o ON o.district = d.name AND o.service = $1 AND o.day = $2::date
ORDER BY d.name, o.hour`, string(service), day.Format(time.DateOnly))
	if err != nil {
		return nil, fmt.Errorf("read the day: %w", err)
	}
	var out []DistrictDay
	var feed Feed
	var hour *int
	var orders *int64
	_, err = pgx.ForEachRow(rows, []any{&feed.District, &feed.CompleteUntil, &hour, &orders}, func() error {
		if len(out) == 0 || out[len(out)-1].District != feed.District {
			d := DistrictDay{Feed: feed}
			for h := range d.Hours {
				// An hour without orders is zero only when the data for it has arrived.
				if hour != nil && !feed.CompleteUntil.Before(day.Add(time.Duration(h+1)*time.Hour)) {
					d.Hours[h] = new(int64)
				}
			}
			out = append(out, d)
		}
		if hour != nil && out[len(out)-1].Hours[*hour] != nil {
			*out[len(out)-1].Hours[*hour] = *orders
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the day: %w", err)
	}
	return out, nil
}

// Seller is a restaurant or shop on the map. Its position is made up.
type Seller struct {
	Name     string
	Lat, Lon float64
}

// Sellers returns every seller of a district.
func Sellers(ctx context.Context, db Querier, service Service, district string) ([]Seller, error) {
	rows, err := db.Query(ctx, "SELECT name, lat, lon FROM sellers WHERE service = $1 AND district = $2", string(service), district)
	if err != nil {
		return nil, fmt.Errorf("read sellers: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Seller])
	if err != nil {
		return nil, fmt.Errorf("read sellers: %w", err)
	}
	return out, nil
}

// Place is a district or a seller. Kind is "district" or the seller's service.
type Place struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	District string `json:"district"`
}

// Places finds districts and sellers by a part of their name: at most 20, districts first.
func Places(ctx context.Context, db Querier, text string) ([]Place, error) {
	rows, err := db.Query(ctx, `SELECT kind, name, district
FROM (SELECT 'district' AS kind, name, name AS district FROM districts
  UNION ALL SELECT service, name, district FROM sellers) places
WHERE strpos(lower(name), lower($1)) > 0
ORDER BY kind <> 'district', strpos(lower(name), lower($1)) > 1, name
LIMIT 20`, text)
	if err != nil {
		return nil, fmt.Errorf("find places: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Place])
	if err != nil {
		return nil, fmt.Errorf("find places: %w", err)
	}
	return out, nil
}
