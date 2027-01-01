package metrics

import (
	"strings"
	"testing"
)

// The pages and the queries must come from the same text (SPEC AC-11).
func TestPagesShowWhatQueriesUse(t *testing.T) {
	if len(All()) != 7 {
		t.Errorf("got %d metrics, want 7", len(All()))
	}
	for _, d := range All() {
		if d.Name == "" || d.Counts == "" || d.Owner == "" || d.Summary == "" || len(d.Rules) < 3 {
			t.Errorf("%s is not described", d.ID)
		}
		sql, err := build(d, Filter{Service: Food, Districts: []string{"Tampines"}}, []Period{{"after", "2026-11-23", "2026-11-29"}}, BySeller, literal)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(d.Code(), d.selection()) || !strings.Contains(sql, d.selection()) {
			t.Errorf("%s: the page and the query differ", d.ID)
		}
		if !strings.Contains(Views, d.view) || !strings.Contains(d.Code(), d.view) || !strings.Contains(d.view, "VIEW "+d.source+" AS") || !strings.Contains(sql, "JOIN "+d.source+" ON") {
			t.Errorf("%s: the view on the page is not the one the query reads", d.ID)
		}
	}
}

// Values never become part of the SQL that is sent.
func TestValuesAreParameters(t *testing.T) {
	d, _ := Get(CompletedOrders)
	nasty := "x'; DROP TABLE orders; --"
	f, p := Filter{Service: Service(nasty), Districts: []string{nasty}, Sellers: []string{nasty}}, []Period{{nasty, "2026-11-23", "2026-11-29"}}
	sql, err := build(d, f, p, BySeller, func(any) string { return "$1" })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sql, "DROP") {
		t.Errorf("a value is in the SQL:\n%s", sql)
	}
	printed, err := build(d, f, p, BySeller, literal)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(printed, "'x''; DROP TABLE orders; --'") != 4 {
		t.Errorf("a printed value is not quoted:\n%s", printed)
	}
}
