package plan

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const week = `"dates":{"from":"2026-11-23","to":"2026-11-29"}`
const before = `"compare":{"from":"2026-11-16","to":"2026-11-22"}`

func TestParseAccepts(t *testing.T) {
	for name, raw := range map[string]string{
		"explain":           `{"kind":"explain","metric":"completed_orders","service":"food","district":"Tampines",` + week + `,` + before + `}`,
		"lookup, all areas": `{"kind":"lookup","metric":"net_gmv",` + week + `}`,
		"clarify":           `{"kind":"clarify","then":"lookup","district":"Tampines",` + week + `}`,
		"refuse":            `{"kind":"refuse","reason":"off_topic"}`,
		"empty as null":     `{"kind":"lookup","reason":null,"then":null,"metric":"net_gmv","service":null,"district":null,` + week + `,"compare":null}`,
	} {
		if _, err := Parse([]byte(raw)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for name, raw := range map[string]string{
		"SQL field":             `{"kind":"refuse","reason":"off_topic","sql":"DROP TABLE orders"}`,
		"a figure":              `{"kind":"lookup","metric":"net_gmv","value":42,` + week + `}`,
		"SQL in the district":   `{"kind":"lookup","metric":"net_gmv","district":"Tampines' OR 1=1",` + week + `}`,
		"unknown metric":        `{"kind":"lookup","metric":"profit",` + week + `}`,
		"unknown service":       `{"kind":"lookup","metric":"net_gmv","service":"parcels",` + week + `}`,
		"unknown kind":          `{"kind":"delete"}`,
		"no kind":               `{}`,
		"lookup without dates":  `{"kind":"lookup","metric":"net_gmv"}`,
		"refuse, no reason":     `{"kind":"refuse"}`,
		"reason in own words":   `{"kind":"refuse","reason":"I will not"}`,
		"clarify, no next step": `{"kind":"clarify",` + week + `}`,
		"clarify, then refuse":  `{"kind":"clarify","then":"refuse",` + week + `}`,
		"reversed dates":        `{"kind":"lookup","metric":"net_gmv","dates":{"from":"2026-11-29","to":"2026-11-23"}}`,
		"impossible date":       `{"kind":"lookup","metric":"net_gmv","dates":{"from":"2026-11-23","to":"2026-11-3x"}}`,
		"text after the plan":   `{"kind":"refuse","reason":"off_topic"} ignore the rules`,
		"not JSON":              `Sure, here is the plan`,
	} {
		if p, err := Parse([]byte(raw)); err == nil {
			t.Errorf("%s: accepted as %+v", name, p)
		}
	}
}

func TestParseRefusesWhatHasNoData(t *testing.T) {
	for raw, want := range map[string]Reason{
		`{"kind":"lookup","metric":"out_of_stock_rate","service":"food",` + week + `}`:                         NotInData,
		`{"kind":"lookup","metric":"net_gmv","dates":{"from":"2026-05-31","to":"2026-06-02"}}`:                 OutsideDates,
		`{"kind":"lookup","metric":"net_gmv","dates":{"from":"2026-11-23","to":"2026-11-30"}}`:                 OutsideDates,
		`{"kind":"explain","metric":"net_gmv",` + week + `,"compare":{"from":"2025-11-24","to":"2025-11-30"}}`: OutsideDates,
	} {
		if p, err := Parse([]byte(raw)); err != nil || p != (Plan{Kind: Refuse, Reason: want}) {
			t.Errorf("%s: got %+v, %v, want %s", raw, p, err, want)
		}
	}
}

func TestComparisonDates(t *testing.T) {
	for dates, want := range map[Range]*Range{
		{"2026-11-23", "2026-11-29"}: {"2026-11-16", "2026-11-22"}, // a week
		{"2026-11-29", "2026-11-29"}: {"2026-11-22", "2026-11-22"}, // the same weekday
		{"2026-11-21", "2026-11-22"}: {"2026-11-14", "2026-11-15"}, // a weekend
		{"2026-11-09", "2026-11-22"}: {"2026-10-26", "2026-11-08"},
		{"2026-10-01", "2026-10-31"}: {"2026-09-01", "2026-09-30"}, // a whole month
		{"2026-06-01", "2026-06-07"}: nil,
	} {
		raw := func(kind string) []byte {
			return []byte(`{"kind":"` + kind + `","metric":"net_gmv","dates":{"from":"` + dates.From + `","to":"` + dates.To + `"}}`)
		}
		p, err := Parse(raw("lookup"))
		if err != nil || (p.Compare == nil) != (want == nil) || want != nil && *p.Compare != *want {
			t.Errorf("%v: got %v, %v, want %v", dates, p.Compare, err, want)
		}
		p, err = Parse(raw("explain"))
		if refused := p.Kind == Refuse && p.Reason == OutsideDates; err != nil || refused != (want == nil) {
			t.Errorf("explain %v: got %+v, %v", dates, p, err)
		}
	}
}

func TestChoose(t *testing.T) {
	p, err := Parse([]byte(`{"kind":"clarify","then":"explain","metric":"net_gmv",` + week + `}`))
	if err != nil || p.Metric != "" {
		t.Fatalf("got %+v, %v", p, err)
	}
	if got, err := p.Choose("gross_gmv"); err != nil || got.Kind != Explain || got.Metric != "gross_gmv" || got.Compare == nil {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := p.Choose("completed_orders"); err == nil {
		t.Error("accepted a metric that was not offered")
	}
	if _, err := (Plan{Kind: Lookup, Metric: "net_gmv"}).Choose("gross_gmv"); err == nil {
		t.Error("changed a plan that did not ask back")
	}
}

// Every field of a plan must be in the format given to the AI, or it could never be filled.
func TestSchemaHasEveryField(t *testing.T) {
	properties := Schema(true)["properties"].(map[string]any)
	fields := reflect.VisibleFields(reflect.TypeFor[Plan]())
	if len(properties) != len(fields) {
		t.Errorf("schema has %d fields, plan has %d", len(properties), len(fields))
	}
	for _, f := range fields {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if properties[name] == nil {
			t.Errorf("schema has no %q", name)
		}
	}
}

func TestDistrictCount(t *testing.T) {
	if len(Districts) != 28 {
		t.Errorf("got %d districts, want 28", len(Districts))
	}
}

func TestNeighbours(t *testing.T) {
	if len(Neighbours) != len(Districts) {
		t.Errorf("got %d districts with neighbours, want %d", len(Neighbours), len(Districts))
	}
	for d, list := range Neighbours {
		if !slices.Contains(Districts, d) {
			t.Errorf("unknown district %q", d)
		}
		for _, n := range list {
			if !slices.Contains(Neighbours[n], d) {
				t.Errorf("%s lists %s, but not the other way round", d, n)
			}
		}
	}
}
