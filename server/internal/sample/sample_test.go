package sample

import (
	"crypto/sha256"
	"fmt"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/errgroup"

	"unpack/internal/metrics"
	"unpack/internal/plan"
)

func newSet(t *testing.T, name string) *Set {
	t.Helper()
	s, err := New(name)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The same data on every run and every processor: the value was made once and is kept in the code.
func TestFingerprint(t *testing.T) {
	s := newSet(t, "small")
	parts := make([]string, s.Parts())
	var g errgroup.Group
	for i := range parts {
		g.Go(func() error {
			h := sha256.New()
			err := s.Make(i, func(c Chunk) error {
				for _, o := range c.Orders {
					o.PlacedAt, o.RefundedAt = o.PlacedAt.UTC(), o.RefundedAt.UTC()
					fmt.Fprintln(h, o)
				}
				_, err := fmt.Fprintln(h, c.Hours, c.Stock)
				return err
			})
			parts[i] = fmt.Sprintf("%x", h.Sum(nil))
			return err
		})
	}
	if err := g.Wait(); err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	for _, v := range s.Sellers() {
		fmt.Fprintln(h, v.ID, v.Name, v.Service, v.District, v.Lat, v.Lon)
	}
	for _, n := range s.Notes() {
		fmt.Fprintln(h, n.ID, n.At.Unix(), n.Source, n.District, n.Sellers, n.Title, n.Body)
	}
	fmt.Fprintln(h, s.Feeds(), parts)
	if got := fmt.Sprintf("%x", h.Sum(nil))[:16]; got != Fingerprint {
		t.Errorf("the small set changed. If that is intended, set Fingerprint to %q", got)
	}
}

// Volumes of SPEC §3, within 10%.
func TestVolumes(t *testing.T) {
	for name, want := range map[string]map[string]int{
		"small": {"districts": 6, "restaurants": 1500, "shops": 15, "food": 370_000, "groceries": 80_000, "stock": 250_000},
		"full":  {"districts": 28, "restaurants": 9000, "shops": 120, "food": 10_000_000, "groceries": 2_000_000, "stock": 13_000_000},
	} {
		s, got := newSet(t, name), map[string]int{}
		for _, a := range s.areas {
			for w := s.firstWeek; w < weeks; w++ {
				n := a.total(w)
				got[string(a.service)] += n + n*3/100 + n*2/1000
				if a.service == metrics.Groceries {
					for _, v := range a.sellers {
						if v.plan == nil || w >= v.plan.opens {
							got["stock"] += 7 * products
						}
					}
				}
			}
			if a.service == metrics.Food {
				got["districts"]++
				got["restaurants"] += len(a.sellers)
			} else {
				got["shops"] += len(a.sellers)
			}
		}
		t.Log(name, got)
		for k, n := range want {
			if off := got[k] - n; off*10 > n || -off*10 > n || k == "districts" && off != 0 {
				t.Errorf("%s %s: got %d, want about %d", name, k, got[k], n)
			}
		}
	}
}

// Last week's orders and change on the approved map, all 28 districts.
func TestMapFigures(t *testing.T) {
	s := newSet(t, "full")
	var names []string
	for i, d := range districts {
		names = append(names, d.name)
		for j, want := range [][2]int{{d.food, d.foodChange}, {d.groceries, d.groceriesChange}} {
			a := s.areas[2*i+j]
			before, after := a.total(w16Nov), a.total(w23Nov)
			// Rounded to a tenth of a percent, halves away from zero.
			change := (2000*max(after-before, before-after) + before) / (2 * before)
			if after < before {
				change = -change
			}
			if after != want[0] || change != want[1] {
				t.Errorf("%s %s: got %d, %d tenths of a percent, want %v", d.name, a.service, after, change, want)
			}
		}
	}
	if !reflect.DeepEqual(names, plan.Districts) {
		t.Errorf("districts differ from the plan's list: %v", names)
	}
}

// The small set is a part of the full set, row for row.
func TestSetsAgree(t *testing.T) {
	small, full := newSet(t, "small"), newSet(t, "full")
	for _, a := range small.areas {
		b := full.areas[a.index]
		for _, w := range []int{w2Nov, w23Nov} {
			x, err := a.orders(w)
			if err != nil {
				t.Fatal(err)
			}
			y, err := b.orders(w)
			if err != nil {
				t.Fatal(err)
			}
			p, err := a.stockChecks(w)
			if err != nil {
				t.Fatal(err)
			}
			q, err := b.stockChecks(w)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(x, y) || !reflect.DeepEqual(a.hoursOnline(w), b.hoursOnline(w)) || !reflect.DeepEqual(p, q) {
				t.Errorf("%s %s differs between the sets", a.district, a.service)
			}
		}
	}
	if !reflect.DeepEqual(small.AnswerKey(), full.AnswerKey()) {
		t.Error("the answer keys differ")
	}
}

func TestSellers(t *testing.T) {
	outlines, err := readOutlines()
	if err != nil {
		t.Fatal(err)
	}
	made := map[string]bool{} // every name the lists allow (SPEC AC-28)
	for _, w := range nameWords {
		for _, d := range nameDishes {
			made[w+" "+d] = true
		}
	}
	for _, n := range shopNames {
		for _, d := range plan.Districts {
			made[n+" "+d] = true
		}
	}
	seen, others := map[string]bool{}, []string{}
	for _, s := range newSet(t, "full").Sellers() {
		if !made[s.Name] {
			others = append(others, s.Name)
		}
		if s.Name == "" || seen[s.Name] {
			t.Errorf("name %q is empty or used twice", s.Name)
		}
		seen[s.Name] = true
		if !inside(point{s.Lon, s.Lat}, outlines[s.District]) {
			t.Errorf("%s is outside %s", s.Name, s.District)
		}
	}
	slices.Sort(others) // written by hand for the stories
	t.Log("names not from the lists:", strings.Join(others, ", "))
	if len(others) > 12 {
		t.Errorf("%d names are not from the lists", len(others))
	}
	square := [][]point{{{0, 0}, {10, 0}, {10, 10}, {0, 10}}}
	if !inside(point{5, 5}, square) || inside(point{15, 5}, square) || inside(point{-5, 5}, square) {
		t.Error("inside is wrong for a square")
	}
}

// Volumes and planted notes of SPEC §3.
func TestNotes(t *testing.T) {
	small, full := newSet(t, "small"), newSet(t, "full")
	in := map[int]Note{}
	for _, n := range full.Notes() {
		if _, twice := in[n.ID]; twice {
			t.Errorf("two notes have the id %d", n.ID)
		}
		in[n.ID] = n
	}
	if n := len(in); n < 3960 || n > 4840 {
		t.Errorf("%d notes in the full set, want about 4,400", n)
	}
	if n := len(small.Notes()); n < 135 || n > 165 {
		t.Errorf("%d notes in the small set, want about 150", n)
	}
	titles, sellers := map[string]bool{}, map[string]Seller{}
	for _, s := range small.Sellers() {
		sellers[s.Name] = s
	}
	for _, n := range small.Notes() {
		if !reflect.DeepEqual(n, in[n.ID]) {
			t.Errorf("the full set has another note %d", n.ID)
		}
		titles[n.Title] = true
		for _, s := range n.Sellers {
			if sellers[s].District != n.District {
				t.Errorf("%q names %q, who is not in %s", n.Title, s, n.District)
			}
		}
	}
	for _, n := range plantedNotes {
		if !titles[n.title] {
			t.Errorf("no note %q", n.title)
		}
		if at, err := time.ParseInLocation("2006-01-02 15:04", n.at, singapore); err != nil || at.Before(firstDay) || !at.Before(today) {
			t.Errorf("%q has the time %s: %v", n.title, n.at, err)
		}
	}
}

// The web server must not be able to read the answer key.
func TestServerHasNoAnswerKey(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "unpack/cmd/unpack").Output()
	if err != nil {
		t.Fatal(err)
	}
	if deps := string(out); !strings.Contains(deps, "unpack/internal/api") || strings.Contains(deps, "unpack/internal/sample") {
		t.Error("the web server must be listed and must not include unpack/internal/sample")
	}
}
