package answer

import (
	"time"

	"unpack/internal/metrics"
)

// LeftOut names the days that are not counted because a district's data is late (SPEC §4.13).
type LeftOut struct {
	Title Line `json:"title"`
	Text  Line `json:"text"`
	// Days are the ones missing at the end of the dates asked about, for the chart.
	Days []string `json:"days"`
	// Counted are the dates that the figures cover, and those they are compared with.
	Counted Line `json:"counted"`
}

// cut shortens periods to the days that are complete, the same number in each, so that a late
// feed never looks like a drop.
type cut struct {
	feed       metrics.Feed
	days       int // none when not one day is complete
	full, kept []metrics.Period
}

func addDays(day string, n int) string { return parse(day).AddDate(0, 0, n).Format(time.DateOnly) }

func lengthOf(p metrics.Period) int {
	return int(parse(p.To).Sub(parse(p.From)).Hours()/24) + 1
}

// cut returns nil when every day is complete for these districts.
func (w *work) cut(districts []string, periods []metrics.Period) *cut {
	feed, late := w.firstLate(districts, periods)
	if !late {
		return nil
	}
	c := &cut{feed: feed, days: -1, full: periods}
	stop := feed.CompleteUntil.In(singapore).Format(time.DateOnly) // the first day that is not complete
	for _, p := range periods {
		if feed.CompleteUntil.Before(endOf(p.To)) {
			n := max(0, lengthOf(metrics.Period{From: p.From, To: stop})-1)
			if c.days < 0 || n < c.days {
				c.days = n
			}
		}
	}
	for _, p := range periods {
		if lengthOf(p) > c.days {
			p.To = addDays(p.From, c.days-1)
		}
		c.kept = append(c.kept, p)
	}
	return c
}

// missing are the spans left out, the one asked about first.
func (c *cut) missing() (out []metrics.Period) {
	for i := len(c.full) - 1; i >= 0; i-- {
		if c.kept[i].To < c.full[i].To {
			out = append(out, metrics.Period{Name: c.full[i].Name, From: addDays(c.kept[i].To, 1), To: c.full[i].To})
		}
	}
	return out
}

// weekdays writes "Mon 23 to Sat 28 Nov" for up to a week, and "1 to 28 Nov" for more.
func weekdays(p metrics.Period) string {
	a, b := parse(p.From), parse(p.To)
	switch n := lengthOf(p); {
	case n == 1 || n > 7:
		return span(p.From, p.To, false)
	case a.Month() == b.Month():
		return a.Format("Mon 2") + " to " + b.Format("Mon 2 Jan")
	}
	return a.Format("Mon 2 Jan") + " to " + b.Format("Mon 2 Jan")
}

func isOrAre(p metrics.Period) string { return pick(p.From == p.To, " is", " are") }

func (c *cut) title() Line {
	gone := c.missing()[0]
	return Line{date(weekdays(gone)), text(isOrAre(gone) + " left out")}
}

// stops writes "Bedok data stops at 18:00 that day."
func (c *cut) stops() Line {
	stop, gone := c.feed.CompleteUntil.In(singapore), c.missing()[0]
	l := Line{name(c.feed.District), text(" data stops at "), date(stop.Format("15:04"))}
	if gone.From == gone.To && stop.Format(time.DateOnly) == gone.From {
		return append(l, text(" that day."))
	}
	return append(l, text(" on "), date(stop.Format("Mon 2 Jan")), text("."))
}

var countWords = []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

// howMany writes "six ", or nothing when there are too many to write as a word.
func (c *cut) howMany() string {
	if c.days < len(countWords) {
		return countWords[c.days] + " "
	}
	return ""
}

func (c *cut) dayWord() string { return pick(c.days == 1, "day", "days") }

func (c *cut) leftOut(everywhere bool) *LeftOut {
	gone := c.missing()
	out := &LeftOut{Title: c.title(), Text: c.stops(), Days: []string{}}
	out.Title = append(out.Title, text(pick(everywhere, " for every district.", ".")))
	if len(gone) > 1 {
		weeks := lengthOf(c.full[0]) == 7 && lengthOf(c.full[1]) == 7
		out.Text = append(out.Text, text(" "), date(weekdays(gone[1])),
			text(isOrAre(gone[1])+" left out too, so both "+pick(weeks, "weeks", "periods")+" have the same "+c.howMany()+c.dayWord()+"."))
	}
	if gone[0].Name == after {
		for day := gone[0].From; day <= gone[0].To; day = addDays(day, 1) {
			out.Days = append(out.Days, day)
		}
	}
	now := c.kept[len(c.kept)-1]
	out.Counted = Line{date(span(now.From, now.To, false))}
	if len(c.kept) > 1 {
		out.Counted = append(out.Counted, text(" against "), date(span(c.kept[0].From, c.kept[0].To, false)))
	}
	return out
}

// receipt writes "Sun 29 Nov 2026, and Sun 22 Nov 2026 to match."
func (c *cut) receipt() string {
	gone := c.missing()
	out := span(gone[0].From, gone[0].To, true)
	if len(gone) > 1 {
		out += ", and " + span(gone[1].From, gone[1].To, true) + " to match"
	}
	return out + "."
}

// WeekDays says which days of a week are counted, "Mon 23 to Sat 28 Nov", and which are not,
// "Sun 29 Nov is left out", when only the first n are complete.
func WeekDays(monday string, n int) (counted, leftOut string) {
	gone := metrics.Period{From: addDays(monday, n), To: addDays(monday, 6)}
	return weekdays(metrics.Period{From: monday, To: addDays(monday, n-1)}), weekdays(gone) + isOrAre(gone) + " left out"
}
