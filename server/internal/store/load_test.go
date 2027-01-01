package store_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"unpack/internal/metrics"
	"unpack/internal/sample"
	"unpack/internal/store"
	"unpack/internal/store/storetest"
)

const testSchema = "sample_test"

// completed adds the week to the view behind every order metric.
const completed = `WITH c AS (SELECT *, date_trunc('week', day)::date AS week FROM completed_orders) `

// TestSampleData loads the small set once and asks the database for everything that was promised.
func TestSampleData(t *testing.T) {
	ctx := context.Background()
	db, reader, s := storetest.Load(t, testSchema)
	if set, _, err := store.Loaded(ctx, db, "no_such_schema"); set != "" || err != nil {
		t.Errorf("without data: got %q, %v", set, err)
	}
	if set, version, err := store.Loaded(ctx, db, testSchema); set != "small" || version != store.Version || err != nil {
		t.Errorf("after loading: got %q %q, %v", set, version, err)
	}

	one := func(sql string, args ...any) string {
		t.Helper()
		var got string
		if err := db.QueryRow(ctx, sql, args...).Scan(&got); err != nil {
			t.Fatalf("%v\n%s", err, sql)
		}
		return got
	}

	// Typed from the approved mockup, not taken from the generator.
	for _, c := range []struct{ name, sql, want string }{
		{"Tampines food per day", `SELECT string_agg(n::text, ' ' ORDER BY day) FROM (SELECT day, count(*) n FROM c WHERE service='food' AND district='Tampines' AND week IN ('2026-11-16','2026-11-23') GROUP BY day) x`,
			"2310 2280 2350 2420 2890 3150 3020 2290 2260 1990 1980 2410 2700 2580"},
		{"Tampines sellers", `SELECT string_agg(seller||' '||b||' '||a, ', ' ORDER BY a-b) FROM (SELECT seller, count(*) FILTER (WHERE week='2026-11-16') b, count(*) FILTER (WHERE week='2026-11-23') a FROM c WHERE service='food' AND district='Tampines' AND week IN ('2026-11-16','2026-11-23') GROUP BY 1 ORDER BY 3-2 LIMIT 500) x WHERE b > 600`,
			"Ah Seng Chicken Rice 1140 310, Prata Corner 905 265, Kopi Station 2 610 290"},
		{"Tampines: no other seller fell as much", `SELECT (count(*) FILTER (WHERE a-b <= -320))||' of '||count(*) FROM (SELECT seller, count(*) FILTER (WHERE week='2026-11-16') b, count(*) FILTER (WHERE week='2026-11-23') a FROM c WHERE service='food' AND district='Tampines' AND week IN ('2026-11-16','2026-11-23') GROUP BY 1) x`, "3 of 415"},
		{"Tampines hours online", `SELECT string_agg(name||' '||b||' '||a, ', ' ORDER BY name) FROM (SELECT name, sum(minutes) FILTER (WHERE day < '2026-11-23')/60 b, sum(minutes) FILTER (WHERE day >= '2026-11-23')/60 a FROM hours_online JOIN sellers s ON s.id=seller_id WHERE day >= '2026-11-16' AND name IN ('Ah Seng Chicken Rice','Prata Corner','Kopi Station 2') GROUP BY 1) x`,
			"Ah Seng Chicken Rice 84 25, Kopi Station 2 56 22, Prata Corner 91 27"},
		{"Tampines money", `SELECT string_agg(concat_ws(' ',i,v,r,i-v-r), ', ' ORDER BY week) FROM (SELECT week, sum(item_cents) i, sum(voucher_cents) v, sum(refund_cents) r FROM c WHERE service='food' AND district='Tampines' AND week >= '2026-11-16' GROUP BY 1) x`,
			"45036900 3598000 520500 40918400, 39876600 3124000 491000 36261600"},
		{"Tampines delivery time and voucher share", `SELECT string_agg(m||' '||v, ', ' ORDER BY week) FROM (SELECT week, percentile_cont(0.5) WITHIN GROUP (ORDER BY delivery_minutes) m, round(100.0*count(*) FILTER (WHERE voucher_cents>0)/count(*),1) v FROM c WHERE service='food' AND district='Tampines' AND week >= '2026-11-16' GROUP BY 1) x`, "27 22.1, 28 21.8"},
		{"Bedok and Pasir Ris food", `SELECT string_agg(n::text, ' ' ORDER BY week) FROM (SELECT week, count(*) n FROM c WHERE service='food' AND district IN ('Bedok','Pasir Ris') AND week >= '2026-11-16' GROUP BY 1) x`, "41300 41050"},
		{"Woodlands shops", `SELECT string_agg(seller||' '||b||' '||a, ', ' ORDER BY a-b) FROM (SELECT seller, count(*) FILTER (WHERE week='2026-11-16') b, count(*) FILTER (WHERE week='2026-11-23') a FROM c WHERE service='groceries' AND district='Woodlands' GROUP BY 1) x`,
			"Basket Hub Woodlands 2140 1530, Daily Crate Causeway 1620 1575, Pantry Lane Marsiling 1100 1075"},
		{"Basket Hub Woodlands stock", `SELECT string_agg(o||' of '||n, ', ' ORDER BY w) FROM (SELECT date_trunc('week', day) w, count(*) FILTER (WHERE out_of_stock) o, count(*) n FROM stock_checks JOIN sellers s ON s.id=seller_id WHERE name='Basket Hub Woodlands' AND day >= '2026-11-16' GROUP BY 1) x`, "256 of 4200, 815 of 4200"},
		{"Bedok on Sat 28 Nov", `SELECT count(*)::text FROM c WHERE service='food' AND district='Bedok' AND day='2026-11-28'`, "3870"},
		{"Bedok feed", `SELECT to_char(complete_until AT TIME ZONE 'Asia/Singapore','YYYY-MM-DD HH24:MI')||' '||(SELECT count(*) FROM orders WHERE district='Bedok' AND placed_at >= complete_until)||' '||(SELECT count(*) > 1000 FROM c WHERE district='Bedok' AND day='2026-11-29') FROM districts WHERE name='Bedok'`, "2026-11-29 18:00 0 true"},
		{"other feeds", `SELECT string_agg(DISTINCT to_char(complete_until AT TIME ZONE 'Asia/Singapore','YYYY-MM-DD HH24:MI'), ' ') FROM districts WHERE name<>'Bedok'`, "2026-11-30 00:00"},
		{"Punggol with and without sellers", `SELECT count(*)||' '||count(seller) FROM c WHERE service='food' AND district='Punggol' AND week='2026-11-23'`, "9655 9412"},
		{"seller-less orders elsewhere", `SELECT count(*)::text FROM c WHERE seller IS NULL AND NOT (service='food' AND district='Punggol' AND week='2026-11-23')`, "0"},
		{"dates", `SELECT min(day)||' '||max(day)||' '||count(DISTINCT day) FROM c`, "2026-11-02 2026-11-29 28"},
		// Planted problems.
		{"cancelled and test orders are left out", `SELECT (count(*) = (SELECT count(*) FROM orders) - (SELECT count(*) FROM orders WHERE is_test OR status='cancelled'))::text FROM c`, "true"},
		{"test orders", `SELECT (count(*) > 500)::text FROM orders WHERE is_test AND status='delivered'`, "true"},
		{"refunds on a later day", `SELECT (count(*) > 1000 AND bool_and(refunded_at > placed_at) AND max(refunded_at) < '2026-11-30 08:00+08')::text FROM orders WHERE (refunded_at AT TIME ZONE 'Asia/Singapore')::date > (placed_at AT TIME ZONE 'Asia/Singapore')::date`, "true"},
		{"five minutes before and after midnight", `SELECT (count(*) FILTER (WHERE t >= '23:55') > 50 AND count(*) FILTER (WHERE t < '00:05') > 50)::text FROM (SELECT (placed_at AT TIME ZONE 'Asia/Singapore')::time t FROM c) x`, "true"},
		// An offline restaurant takes no orders, and one that is online is open when it takes them.
		{"orders while offline", `SELECT count(*)::text FROM c JOIN restaurant_hours h ON h.seller=c.seller AND h.day=c.day WHERE h.minutes=0`, "0"},
		{"orders without hours", `SELECT count(*)::text FROM c LEFT JOIN restaurant_hours h ON h.seller=c.seller AND h.day=c.day WHERE c.service='food' AND c.seller IS NOT NULL AND h.day IS NULL`, "0"},
	} {
		if got := one(completed + c.sql); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}

	t.Run("answer key", func(t *testing.T) { checkAnswerKey(t, s.AnswerKey(), one) })

	t.Run("the reading user", func(t *testing.T) {
		for _, c := range []struct{ name, sql, want string }{
			{"write", "BEGIN READ WRITE; UPDATE orders SET item_cents = 1", "42501"},
			{"delete", "BEGIN READ WRITE; DELETE FROM orders", "42501"},
			{"create", "BEGIN READ WRITE; CREATE TABLE sample_test.x (i int)", "42501"},
			{"create in public", "BEGIN READ WRITE; CREATE TABLE public.x (i int)", "42501"},
			{"temporary table", "BEGIN READ WRITE; CREATE TEMP TABLE x (i int)", "42501"},
			{"become the owner", "SET ROLE unpack", "42501"},
			{"write without trying to get round it", "DELETE FROM orders", "25006"},
			{"read passwords", "SELECT rolpassword FROM pg_authid", "42501"},
			{"read a table outside the sample data", "SELECT * FROM public.reader_test", "42501"},
		} {
			if c.name == "read a table outside the sample data" {
				if _, err := db.Exec(ctx, "CREATE TABLE IF NOT EXISTS public.reader_test (i int)"); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if _, err := db.Exec(ctx, "DROP TABLE public.reader_test"); err != nil {
						t.Error(err)
					}
				}()
			}
			conn, err := reader.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			_, err = conn.Conn().PgConn().Exec(ctx, c.sql).ReadAll()
			conn.Hijack().Close(ctx) // its settings were changed
			var refused *pgconn.PgError
			if !errors.As(err, &refused) || refused.Code != c.want {
				t.Errorf("%s: got %v, want error %s", c.name, err, c.want)
			}
		}
		var limit string
		if err := reader.QueryRow(ctx, "SHOW statement_timeout").Scan(&limit); err != nil || limit != "5s" {
			t.Errorf("time limit: got %q, %v", limit, err)
		}
	})

	t.Run("a failed load keeps the old data", func(t *testing.T) {
		stopped, cancel := context.WithCancel(ctx)
		next, err := sample.New("small")
		if err != nil {
			t.Fatal(err)
		}
		// Stops the load once the new tables hold rows.
		rows := make(chan int, 1)
		go func() {
			defer cancel()
			n := 0
			for start := time.Now(); n == 0 && time.Since(start) < 10*time.Second; time.Sleep(5 * time.Millisecond) {
				if err := db.QueryRow(ctx, "SELECT count(*) FROM sample_test_new.orders").Scan(&n); err != nil {
					n = 0 // not created yet
				}
			}
			rows <- n
		}()
		if err := store.Load(stopped, db, next, testSchema); err == nil {
			t.Fatal("the stopped load reported success")
		}
		if n := <-rows; n == 0 {
			t.Fatal("the load was not stopped halfway")
		}
		if got := one(completed + "SELECT count(*)::text FROM c WHERE service='food' AND district='Tampines' AND week='2026-11-23'"); got != "16210" {
			t.Errorf("old data: got %s", got)
		}
	})
}

// checkAnswerKey compares every figure in the key with the database, and applies the rule of
// SPEC §4.4: the fewest sellers, at most three, that make up at least 75% of the change.
func checkAnswerKey(t *testing.T, key []sample.Story, one func(string, ...any) string) {
	causes, services := map[sample.Cause]bool{}, map[metrics.Service]bool{}
	for _, st := range key {
		causes[st.Cause], services[st.Service] = true, true
		name := fmt.Sprintf("story %d, %s %s", st.ID, st.District, st.Service)
		args := []any{string(st.Service), st.District, st.CompareWeek, st.Week}
		const area = ` FROM c WHERE service=$1 AND district=$2 AND week IN ($3::date, $4::date)`
		if got, want := one(completed+`SELECT count(*) FILTER (WHERE week=$3::date)||' '||count(*) FILTER (WHERE week=$4::date)`+area, args...),
			fmt.Sprint(st.Before, " ", st.After); got != want {
			t.Errorf("%s: orders %s, key says %s", name, got, want)
		}

		top := one(completed+`, m AS (SELECT seller, count(*) FILTER (WHERE week=$3::date) b, count(*) FILTER (WHERE week=$4::date) a`+area+` GROUP BY 1),
			r AS (SELECT *, row_number() OVER (ORDER BY (a-b)*sign($5::int) DESC, seller) n, sum(a-b) OVER (ORDER BY (a-b)*sign($5::int) DESC, seller) run FROM m)
			SELECT coalesce((SELECT string_agg(seller||' '||b||' '||a, ', ' ORDER BY n) FROM r WHERE n <= (SELECT min(n) FROM r WHERE n <= 3 AND run*sign($5::int)*100 >= abs($5::int)*75)), 'spread')`,
			append(args, st.After-st.Before)...)
		named := map[string]bool{}
		for _, v := range st.Sellers {
			named[v.Name] = true
			if got, want := one(completed+`SELECT count(*) FILTER (WHERE week=$3::date)||' '||count(*) FILTER (WHERE week=$4::date)`+area+` AND seller=$5`, append(args, v.Name)...),
				fmt.Sprint(v.Before, " ", v.After); got != want {
				t.Errorf("%s: %s had %s, key says %s", name, v.Name, got, want)
			}
		}
		t.Logf("%s, %s: %d to %d. By the rule: %s", name, st.Cause, st.Before, st.After, top)
		if got := 1 + strings.Count(top, ","); top == "spread" && len(st.Sellers) != 0 || top != "spread" && got != len(st.Sellers) {
			t.Errorf("%s: the rule gives %q, key names %d sellers", name, top, len(st.Sellers))
		}

		if st.Evidence == nil {
			if st.Cause != sample.Unexplained && st.Cause != sample.SellerNew {
				t.Errorf("%s has no evidence", name)
			}
			continue
		}
		sellers := []string{}
		for n := range named {
			sellers = append(sellers, n)
		}
		var sql string
		switch st.Evidence.Metric {
		case metrics.HoursOnline:
			sql = `SELECT sum(minutes) FILTER (WHERE day < $4::date)/60||' '||sum(minutes) FILTER (WHERE day >= $4::date)/60 FROM hours_online JOIN sellers s ON s.id=seller_id WHERE s.service=$1 AND s.district=$2 AND name=ANY($5) AND day >= $3::date AND day < $4::date+7`
		case metrics.OutOfStockRate:
			sql = `SELECT count(*) FILTER (WHERE out_of_stock AND day < $4::date)||' '||count(*) FILTER (WHERE out_of_stock AND day >= $4::date) FROM stock_checks JOIN sellers s ON s.id=seller_id WHERE s.service=$1 AND s.district=$2 AND name=ANY($5) AND day >= $3::date AND day < $4::date+7`
		case metrics.DeliveryTime:
			sql = `SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY delivery_minutes) FILTER (WHERE week=$3::date)||' '||percentile_cont(0.5) WITHIN GROUP (ORDER BY delivery_minutes) FILTER (WHERE week=$4::date)` + area + ` AND (seller=ANY($5) OR $5='{}')`
		case metrics.VoucherShare:
			// The share is exact to one order.
			sql = `SELECT round(1000.0*count(*) FILTER (WHERE voucher_cents>0 AND week=$3::date)/count(*) FILTER (WHERE week=$3::date))||' '||round(1000.0*count(*) FILTER (WHERE voucher_cents>0 AND week=$4::date)/count(*) FILTER (WHERE week=$4::date))` + area + ` AND (seller=ANY($5) OR $5='{}')`
		}
		if got, want := one(completed+sql, append(args, sellers)...), fmt.Sprint(st.Evidence.Before, " ", st.Evidence.After); got != want {
			t.Errorf("%s: %s %s, key says %s", name, st.Evidence.Metric, got, want)
		}
	}
	if len(key) < 12 || len(services) != 2 {
		t.Errorf("%d stories for %d services, want at least 12 for 2", len(key), len(services))
	}
	for _, c := range []sample.Cause{sample.SellerOffline, sample.OutOfStock, sample.VoucherEnded, sample.SlowDelivery, sample.SellerNew, sample.Unexplained} {
		if !causes[c] {
			t.Errorf("no story for %s", c)
		}
	}
}
