package ask

import (
	"encoding/json"
	"strings"
	"time"

	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/store/questions"
)

// mapWords are the questions the map offers. Explaining needs a change worth explaining.
var mapWords = []struct {
	id, before, after string
	kind              plan.Kind
}{
	{"change", "How did ", " orders change in ", plan.Lookup},
	{"drop", "Why did ", " orders drop in ", plan.Explain},
	{"rise", "Why did ", " orders rise in ", plan.Explain},
}

// MapQuestion is what the map suggests to ask about a district's last week.
func MapQuestion(service metrics.Service, district string, before, after int64) string {
	word := 0
	if MovedALot(before, after) {
		word = 1
		if after > before {
			word = 2
		}
	}
	return mapQuestion(word, service, district)
}

// MovedALot is true from a change of 5%.
func MovedALot(before, after int64) bool {
	n := after - before
	return before > 0 && max(n, -n)*20 >= before
}

func mapQuestion(word int, service metrics.Service, district string) string {
	noun := "food"
	if service == metrics.Groceries {
		noun = "grocery"
	}
	return mapWords[word].before + noun + mapWords[word].after + district + " last week?"
}

// onMap are the questions the map can offer, with their plans. Like the examples they use no AI,
// cost nothing and are not stored (SPEC §4.8).
var onMap = func() []questions.Question {
	end, err := time.Parse(time.DateOnly, plan.LastDay)
	if err != nil {
		return nil // TestMap fails
	}
	dates := &plan.Range{From: end.AddDate(0, 0, -6).Format(time.DateOnly), To: plan.LastDay}
	var list []savedQuestion
	for i, word := range mapWords {
		for _, service := range []metrics.Service{metrics.Food, metrics.Groceries} {
			for _, district := range plan.Districts {
				p, err := json.Marshal(plan.Plan{Kind: word.kind, Metric: metrics.CompletedOrders, Service: service, District: district, Dates: dates})
				if err != nil {
					return nil
				}
				id := strings.ToLower(strings.ReplaceAll("map-"+word.id+"-"+string(service)+"-"+district, " ", "-"))
				list = append(list, savedQuestion{id, mapQuestion(i, service, district), p})
			}
		}
	}
	return parsed(list)
}()
