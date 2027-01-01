package sample

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math/rand/v2"

	"unpack/internal/metrics"
)

// Seller is a restaurant or a grocery shop. Positions are in millionths of a degree.
type Seller struct {
	ID       int
	Name     string
	Service  metrics.Service
	District string
	Lat, Lon int

	open, close int // usual hours of the day
	weight      int // share of the orders that are not fixed by a story
	plan        *fixedSeller
}

// Outlines are rings of longitude and latitude in millionths of a degree, simplified from
// "Master Plan 2019 Planning Area Boundary (No Sea)", data.gov.sg.
//
//go:embed outlines.json
var outlinesJSON []byte

type point = [2]int

func readOutlines() (map[string][][]point, error) {
	var out map[string][][]point
	if err := json.Unmarshal(outlinesJSON, &out); err != nil {
		return nil, fmt.Errorf("read outlines: %w", err)
	}
	return out, nil
}

// inside counts how many edges a line going east from p crosses, in whole numbers.
func inside(p point, rings [][]point) bool {
	in := false
	for _, ring := range rings {
		for i, a := range ring {
			b := ring[(i+1)%len(ring)]
			if (a[1] > p[1]) == (b[1] > p[1]) {
				continue
			}
			side := (b[0]-a[0])*(p[1]-a[1]) - (p[0]-a[0])*(b[1]-a[1])
			if (side > 0) == (b[1] > a[1]) {
				in = !in
			}
		}
	}
	return in
}

func pointIn(rings [][]point, r *rand.Rand) point {
	lo, hi := rings[0][0], rings[0][0]
	for _, ring := range rings {
		for _, p := range ring {
			lo = point{min(lo[0], p[0]), min(lo[1], p[1])}
			hi = point{max(hi[0], p[0]), max(hi[1], p[1])}
		}
	}
	for {
		p := point{lo[0] + r.IntN(hi[0]-lo[0]), lo[1] + r.IntN(hi[1]-lo[1])}
		if inside(p, rings) {
			return p
		}
	}
}

// Made-up names are a word and a dish. Words are plain things, never a surname or a known brand.
var nameWords = []string{
	"Acorn", "Almond", "Amber", "Anchor", "Apron", "Arbour", "Attic", "Balcony", "Bamboo", "Banyan",
	"Barley", "Beacon", "Bicycle", "Birch", "Blanket", "Bluebell", "Bobbin", "Bramble", "Brass Bowl", "Bucket",
	"Button", "Cabin", "Camphor", "Candle", "Canvas", "Carousel", "Cedar", "Chalkboard", "Charcoal", "Chimney",
	"Clay Pot", "Cloud", "Clover", "Cobble", "Compass", "Copper Ladle", "Coral", "Corner", "Cotton", "Courtyard",
	"Cricket", "Cushion", "Dandelion", "Doorstep", "Driftwood", "Drizzle", "Ember", "Enamel", "Feather", "Fern",
	"Ferry", "Firefly", "Flagstone", "Flask", "Footbridge", "Garden Gate", "Ginger Root", "Granite", "Hammock", "Harbour",
	"Hazel", "Heron", "Hillside", "Honeycomb", "Indigo", "Ironwood", "Ivy", "Jetty", "Juniper", "Kettle",
	"Kingfisher", "Kite", "Ladder", "Lantern", "Lattice", "Lighthouse", "Linen", "Little Spoon", "Loft", "Lotus Leaf",
	"Mallet", "Maple", "Marble", "Meadow", "Midnight", "Mortar", "Mosaic", "Moss", "Nutmeg", "Oak Table",
	"Orchard Lane", "Paper Lamp", "Pebble", "Pewter", "Pinecone", "Pocket", "Porcelain", "Quill", "Rain Tree", "Rattan",
	"Riverbank", "Rooftop", "Sampan", "Sandpiper", "Shutter", "Silk Thread", "Slate", "Smoke Ring", "Staircase", "Stone Mill",
	"Sunbird", "Tangerine", "Teacup", "Thimble", "Three Bowls", "Trellis", "Umbrella", "Veranda", "Windmill", "Wooden Spoon",
}

var nameDishes = []string{
	"Chicken Rice", "Laksa", "Prata", "Nasi Lemak", "Satay", "Mee Goreng", "Fishball Noodles", "Prawn Noodles", "Wonton Noodles", "Duck Rice",
	"Claypot Rice", "Economy Rice", "Carrot Cake", "Hokkien Mee", "Char Kway Teow", "Rojak", "Popiah", "Congee", "Dim Sum", "Dumplings",
	"Mala", "Hotpot", "Steamboat", "Zi Char", "Fish Soup", "Yong Tau Foo", "Ban Mian", "Lor Mee", "Mee Soto", "Mee Rebus",
	"Nasi Padang", "Biryani", "Thosai", "Curry House", "Tandoor", "Banana Leaf", "Vegetarian", "Salads", "Poke", "Grain Bowls",
	"Sushi", "Ramen", "Udon", "Donburi", "Bento", "Curry Rice", "Yakitori", "Korean Grill", "Bibimbap", "Fried Chicken",
	"Pho", "Banh Mi", "Thai Kitchen", "Tom Yum", "Burgers", "Pizza", "Pasta", "Tacos", "Burritos", "Kebabs",
	"Falafel", "Sandwiches", "Toast", "Kopi", "Coffee", "Bubble Tea", "Juice Bar", "Desserts", "Ice Cream", "Waffles",
	"Pancakes", "Bakery", "Cakes", "Doughnuts", "Seafood", "Grill", "Steaks", "Soup Kitchen", "Noodle Bar", "Bistro",
}

// Shops are named after one of these and their district.
var shopNames = []string{"Basket Hub", "Daily Crate", "Pantry Lane", "Corner Larder", "Harvest Shelf"}

// Opening hours of ordinary restaurants. Some never close, so orders fall around midnight.
var openingHours = [][2]int{{10, 22}, {10, 22}, {10, 22}, {8, 20}, {8, 21}, {11, 23}, {11, 24}, {7, 19}, {16, 24}, {0, 24}}

// makeSellers returns every seller of the full set, in a fixed order, so an ID means the
// same seller in both sets.
func makeSellers(areas []*area) error {
	outlines, err := readOutlines()
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, a := range areas {
		for i := range a.fixed {
			taken[a.fixed[i].name] = true
		}
	}
	var names []string
	for _, w := range nameWords {
		for _, d := range nameDishes {
			if n := w + " " + d; !taken[n] {
				names = append(names, n)
			}
		}
	}
	r := stream("names")
	r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })

	id := 0
	for _, a := range areas {
		r := stream("sellers", string(a.service), a.district)
		add := func(s Seller) {
			id++
			p := pointIn(outlines[a.district], r)
			s.ID, s.Service, s.District, s.Lon, s.Lat = id, a.service, a.district, p[0], p[1]
			a.sellers = append(a.sellers, s)
		}
		used := map[string]bool{}
		for i := range a.fixed {
			if f := &a.fixed[i]; f.name != "" {
				add(Seller{Name: f.name, open: f.open, close: f.close, plan: f})
				used[f.name] = true
			}
		}
		for n := 0; len(a.sellers) < a.sellerCount; n++ {
			if a.service == metrics.Groceries {
				name := shopNames[n%len(shopNames)] + " " + a.district
				if a.shopNames != nil {
					name = a.shopNames[n]
				}
				if !used[name] {
					add(Seller{Name: name, open: 8, close: 22, weight: 60 + r.IntN(40)})
				}
				continue
			}
			if len(names) == 0 {
				return fmt.Errorf("not enough names for %s", a.district)
			}
			s := Seller{Name: names[0], weight: 20 + r.IntN(60)}
			names = names[1:]
			switch k := r.IntN(100); {
			case k < 2:
				s.weight *= 5
			case k < 14:
				s.weight *= 3
			}
			h := openingHours[r.IntN(len(openingHours))]
			s.open, s.close = h[0], h[1]
			add(s)
		}
	}
	return nil
}
