package why

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"unpack/internal/answer"
	"unpack/internal/metrics"
)

var numbers = []string{"no", "one", "two", "three"}

const mostRuledOut = 5

func line(s string) answer.Line { return answer.Line{answer.Words(s)} }

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func pick[T any](yes bool, a, b T) T {
	if yes {
		return a
	}
	return b
}

func (s *search) noun(n int) string { return answer.Noun(s.plan.Service, n) }

// these is "three restaurants", and for one its noun alone.
func (s *search) these(n int) string {
	if n == 1 {
		return s.noun(1)
	}
	return numbers[n] + " " + s.noun(n)
}

func (s *search) place() string {
	if s.plan.District == "" {
		return "their districts"
	}
	return s.plan.District
}

// fell is true when the sellers together went down.
func (s *search) fell() bool { return strings.HasPrefix(s.row(s.sellers[0]), "−") }

// row is a seller's change as the answer shows it.
func (s *search) row(seller string) string {
	for _, r := range s.answer.Sellers.Rows {
		if r.Name.String() == seller && r.Change != nil {
			return r.Change.Text
		}
	}
	return ""
}

// question is asked at the top of the page.
func (s *search) question() string {
	n := len(s.sellers)
	who := "these " + s.these(n)
	if n == 1 {
		who = s.sellers[0]
	} else if s.plan.District != "" {
		who += " in " + s.plan.District
	}
	switch {
	case len(s.offline) == n:
		return "Why did " + who + " go offline?"
	case s.answer.Cause == answer.OutOfStock:
		return "Why did " + who + " run out of more products?"
	}
	def, _ := metrics.Get(s.plan.Metric)
	what := pick(def.Unit == metrics.Orders, "orders", def.Name)
	return "Why did " + what + pick(s.fell(), " fall", " rise") + " at " + who + "?"
}

// change is "830 fewer orders."
func (s *search) change(seller string) answer.Line {
	text := s.row(seller)
	def, _ := metrics.Get(s.plan.Metric)
	if def.Unit != metrics.Orders {
		return answer.Line{answer.Words(def.Name + ": "), {Kind: answer.Figure, Text: text, Receipt: "sellers"}, answer.Words(".")}
	}
	size, fewer := strings.CutPrefix(text, "−")
	return answer.Line{{Kind: answer.Figure, Text: strings.TrimPrefix(size, "+"), Receipt: "sellers"}, answer.Words(pick(fewer, " fewer", " more") + " orders.")}
}

// firstStep says when each seller went offline, or how its orders changed.
func (s *search) firstStep() Step {
	if len(s.offline) == 0 {
		var found answer.Line
		for i, name := range s.sellers {
			if i > 0 {
				found = append(found, answer.Words(" "))
			}
			if len(s.sellers) > 1 {
				found = append(found, answer.Piece{Kind: answer.Name, Text: name}, answer.Words(": "))
			}
			found = append(found, s.change(name)...)
		}
		return Step{Done: line("Read the change in the answer"), Found: found}
	}
	return Step{Done: line(pick(len(s.sellers) == 1, "Looked up when it went offline", "Looked up when each one went offline")), Found: s.offlineDays("", "from", ".")}
}

// offlineDays writes the sellers by the day they went offline: "A and B went offline on Wed 25 Nov, C on Thu 26 Nov".
func (s *search) offlineDays(did, on, end string) answer.Line {
	days := slices.Sorted(maps.Values(s.offline))
	days = slices.Compact(days)
	var out answer.Line
	for i, day := range days {
		var who []string
		for _, name := range s.sellers {
			if s.offline[name] == day {
				who = append(who, name)
			}
		}
		if i > 0 {
			out = append(out, answer.Words(pick(i == len(days)-1, " and ", ", ")))
		}
		out = append(append(out, answer.Names(who)...), answer.Words(pick(i == 0, did, "")+" "+on+" "), answer.Piece{Kind: answer.Date, Text: answer.Dates(day, day)})
	}
	return append(out, answer.Words(end))
}

// countNotes says how many notes a search added.
func countNotes(fresh []metrics.Note, before bool) string {
	what := pick(before, " more", pick(len(fresh) == 1, " note", " notes"))
	switch len(fresh) {
	case 0:
		return pick(before, "Nothing new", "No notes")
	case 1:
		return "1" + what + ": “" + fresh[0].Title + "”"
	}
	return fmt.Sprint(len(fresh)) + what
}

func from(n metrics.Note) string {
	switch {
	case n.Source == "incident_log":
		return "Incident log"
	case n.Source == "operations_log":
		return "Operations log"
	case len(n.Sellers) == 1:
		return n.Sellers[0]
	}
	return "A seller"
}

// source is "Message from the restaurant, Wed 25 Nov, 12:05".
func (s *search) source(n metrics.Note, name string) string {
	who := from(n)
	if n.Source == "seller" {
		who = "Message from " + name
	}
	return who + ", " + strings.Replace(answer.Written(n.At), " 2026", "", 1)
}

// write makes the page from what passed the checks.
func (s *search) write(r reported) {
	out := s.out
	out.Found = len(r.sellers) > 0
	used := map[int][]string{} // by note, the sellers it counts for
	for _, name := range s.sellers {
		v := Seller{Name: name, Change: s.change(name)}
		if day := s.offline[name]; day != "" {
			v.Change = append(v.Change, answer.Words(" Offline from "), answer.Piece{Kind: answer.Date, Text: answer.Dates(day, day)}, answer.Words("."))
		}
		if found, ok := r.sellers[name]; ok {
			v.Cause, v.Title = found.cause, wordsOf(found.cause).title
			v.Quote, v.Note, v.Source = found.quote, found.note.ID, s.source(found.note, "the "+s.noun(1))
			used[found.note.ID] = append(used[found.note.ID], name)
		}
		out.Sellers = append(out.Sellers, v)
	}
	for _, id := range slices.SortedFunc(maps.Keys(used), func(a, b int) int { return s.notes[a].At.Compare(s.notes[b].At) }) {
		out.Notes = append(out.Notes, s.note(s.notes[id], used[id], r))
	}
	s.done(s.lastStep(used))
	s.ruleOut(r, used)
	if !out.Found {
		out.Headline = "No note says why"
		if len(s.offline) == len(s.sellers) {
			out.Lead = append(s.offlineDays(" went offline", "on", ". "), answer.Words("Nothing written around then gives a reason, so any answer would be a guess."))
		} else {
			out.Lead = line("Nothing written around the time of the change gives a reason, so any answer would be a guess.")
		}
		out.Ask = "the " + s.these(len(s.sellers))
		return
	}
	out.Headline = s.headline()
	out.Lead = line("This comes from " + pick(len(used) == 1, "a note", "notes") + " written " + pick(s.sameDay(used), pick(len(r.sellers) == 1, "on the day it went offline.", "on the day each "+s.noun(1)+" went offline."), "around the time of the change."))
	out.Caveat = "Notes are what people wrote, not measurements. They make a reason likely, not certain."
}

// sameDay is true when every seller's note was written the day it went offline.
func (s *search) sameDay(used map[int][]string) bool {
	for id, names := range used {
		for _, name := range names {
			if day := s.offline[name]; day == "" || answer.DaysBetween(day, s.notes[id].At) != 0 {
				return false
			}
		}
	}
	return true
}

func (s *search) lastStep(used map[int][]string) Step {
	found := "None of them gives a reason that fits"
	switch n := len(used); {
	case len(s.notes) == 0:
		found = "There was no note to check"
	case n > 0:
		found = fmt.Sprint(n) + pick(n == 1, " note names the ", " notes name the ") + s.noun(1) + pick(n == 1, " and was", " and were") + " written " +
			pick(s.sameDay(used), "the day it went offline", "when the change happened")
	}
	return Step{Done: line("Checked each note against the numbers"), Found: line(found)}
}

// headline names the reasons: "Likely a power cut at two of them, and a broken tablet at the third".
func (s *search) headline() string {
	type group struct {
		phrase string
		n      int
	}
	var groups []group
	n := len(s.sellers)
	found := 0
	for _, c := range causes {
		g := group{phrase: c.phrase}
		for _, v := range s.out.Sellers {
			if v.Cause == c.id {
				g.n++
			}
		}
		if g.n > 0 {
			groups = append(groups, g)
			found += g.n
		}
	}
	slices.SortStableFunc(groups, func(a, b group) int { return cmp.Compare(b.n, a.n) })
	first := groups[0]
	switch {
	case n == 1:
		return "Likely " + first.phrase
	case len(groups) == 1 && found == n:
		return "Likely " + first.phrase + " at " + pick(n == 2, "both", "all three")
	case len(groups) == 1:
		return "Likely " + first.phrase + " at " + numbers[first.n] + " of the " + numbers[n]
	case len(groups) == 3:
		return "Likely a different reason at each of the three"
	}
	last := pick(found < n, "another", pick(n == 2, "the other", "the third"))
	return "Likely " + first.phrase + " at " + pick(first.n == 1, "one", numbers[first.n]+" of them") + ", and " + groups[1].phrase + " at " + last
}

// note is a quoted note in full, with the checks it passed.
func (s *search) note(n metrics.Note, names []string, r reported) Note {
	out := Note{ID: n.ID, Title: n.Title, From: from(n), Role: "written by the operations team", Written: answer.Written(n.At), About: n.Sellers, Body: n.Body}
	many := len(names) > 1
	it := pick(many, "they", "it")
	whose := "It names " + pick(many, pick(len(names) == 2, "both ", "all three ")+s.noun(2), "the "+s.noun(1))
	if n.Source == "seller" {
		out.Role, whose = "message to support", "It comes from the "+s.noun(1)+" itself"
	}
	when := "It was written when the change happened"
	if day := s.offline[names[0]]; day != "" {
		when = "It was written " + map[int]string{-1: "the day before ", 0: "the day ", 1: "the day after "}[answer.DaysBetween(day, n.At)] + it + " went offline"
	}
	out.Checks = []string{whose, when, "The words quoted are exactly as written"}
	for _, name := range names {
		if q := r.sellers[name].quote; !slices.Contains(out.Quotes, q) {
			out.Quotes = append(out.Quotes, q)
		}
	}
	return out
}

// ruleOut lists the notes that could be taken for the reason: those that name a seller, and
// those the AI pointed out that read like a reason or that a metric disproved.
func (s *search) ruleOut(r reported, used map[int][]string) {
	for _, id := range slices.SortedFunc(maps.Keys(s.notes), func(a, b int) int { return s.notes[a].At.Compare(s.notes[b].At) }) {
		n := s.notes[id]
		metric, pointedOut := r.notUsed[id]
		var own []string
		for _, name := range n.Sellers {
			if slices.Contains(s.sellers, name) {
				own = append(own, name)
			}
		}
		if used[id] != nil || len(own) == 0 && (!pointedOut || metric == "" && !looksLike(n.Body)) || len(s.out.RuledOut) == mostRuledOut {
			continue
		}
		about := line("It gives no reason for " + pick(len(s.offline) > 0, "going offline.", "the change."))
		early := len(own) > 0 && !slices.ContainsFunc(own, func(name string) bool {
			first, last := s.window(name)
			return answer.DaysBetween(first, n.At) >= 0 && answer.DaysBetween(last, n.At) <= 0
		})
		switch {
		case len(n.Sellers) > 0 && len(own) == 0:
			about = append(append(line("It is about "), answer.Names(n.Sellers)...), answer.Words("."))
		case early:
			about = line("It was not written around the time of the change.")
		case metric != "":
			m := s.measured[metric]
			about = answer.Line{answer.Words(m.Topic + " was "), m.After, answer.Words(", against "), m.Before, answer.Words(" before.")}
		case len(own) > 0 && slices.ContainsFunc(own, func(name string) bool { return r.sellers[name].quote != "" }) && !pointedOut && looksLike(n.Body):
			about = line("Another note gives the reason better.")
		}
		quote, _, _ := strings.Cut(n.Body, "\n")
		s.out.RuledOut = append(s.out.RuledOut, RuledOut{quote, s.source(n, from(n)), about})
	}
}
