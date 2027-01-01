// Package why looks for the reason behind a change in what people wrote (SPEC §4.10). The AI
// chooses each step from a fixed list. Code runs it, checks what the AI reports and writes the page.
package why

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"unpack/internal/answer"
	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/trace"
)

// MaxSteps is how many steps the AI may take, its report included.
const MaxSteps = 8

const mostNotes = 15 // in one search

// ErrUnfinished means the AI used all its steps without a report.
var ErrUnfinished = errors.New("the search ended without a report")

// DB reads the sample data.
type DB interface {
	answer.Beginner
	metrics.Querier
}

// Choice is the next step the AI wants: one of Tools, with its input.
type Choice struct {
	Tool  string          `json:"tool"`
	Input json.RawMessage `json:"input"`
}

// Chooser chooses steps. said is the brief at first, and then what came of the last choice.
type Chooser interface {
	Next(ctx context.Context, said string) (Choice, error)
}

// Step is a step that is done, and what it found. The first one has the question, which is not
// known before.
type Step struct {
	Question string      `json:"question,omitempty"`
	Done     answer.Line `json:"done"`
	Found    answer.Line `json:"found"`
}

// Reason is everything the page needs.
type Reason struct {
	Question string      `json:"question"`
	Found    bool        `json:"found"`
	Headline string      `json:"headline"`
	Lead     answer.Line `json:"lead"`
	Sellers  []Seller    `json:"sellers"`
	Caveat   string      `json:"caveat,omitempty"`
	RuledOut []RuledOut  `json:"ruled_out,omitempty"`
	Steps    []Step      `json:"steps"`
	// Ask is who could know, when no note says why.
	Ask      string            `json:"ask,omitempty"`
	Notes    []Note            `json:"notes,omitempty"`
	Receipts []*answer.Receipt `json:"receipts,omitempty"`
}

// Seller is a restaurant or shop with its likely reason. Without one, Note is zero.
type Seller struct {
	Name   string      `json:"name"`
	Change answer.Line `json:"change"`
	Cause  Cause       `json:"cause,omitempty"`
	Title  string      `json:"title,omitempty"`
	Quote  string      `json:"quote,omitempty"`
	Note   int         `json:"note,omitempty"`
	Source string      `json:"source,omitempty"`
}

// RuledOut is a note that does not explain the change.
type RuledOut struct {
	Quote  string      `json:"quote"`
	Source string      `json:"source"`
	Why    answer.Line `json:"why"`
}

// Note is a quoted note in full.
type Note struct {
	ID      int      `json:"id"`
	Title   string   `json:"title"`
	From    string   `json:"from"`
	Role    string   `json:"role"`
	Written string   `json:"written"`
	About   []string `json:"about"`
	Body    string   `json:"body"`
	Quotes  []string `json:"quotes"`
	Checks  []string `json:"checks"`
}

// Offered is true for an answer whose change can have a reason in the notes: it names sellers, and
// they are neither new nor back after a break.
func Offered(a *answer.Answer) bool {
	return a != nil && a.Status == answer.Ready && len(a.Named) > 0 && a.Plan.Compare != nil && a.Cause != answer.NewSeller && a.Cause != answer.BackOnline
}

// search is one search being made.
type search struct {
	db       DB
	plan     plan.Plan
	answer   *answer.Answer
	sellers  []string
	offline  map[string]string // the day each one went offline
	notes    map[int]metrics.Note
	searched map[string]map[string]bool // the days whose notes were all read, by what they are about
	measured map[metrics.ID]answer.Checked
	returned bool // whether a report went back once
	out      *Reason
	step     func(Step)
}

// Find looks for the reason behind an answer. step hears about each step that is done.
func Find(ctx context.Context, db DB, a *answer.Answer, c Chooser, step func(Step)) (*Reason, error) {
	s := &search{db: db, plan: a.Plan, answer: a, sellers: a.Named, notes: map[int]metrics.Note{}, searched: map[string]map[string]bool{aboutSellers: {}, aboutDistrict: {}},
		measured: map[metrics.ID]answer.Checked{}, out: &Reason{}, step: step}
	if s.step == nil {
		s.step = func(Step) {}
	}
	var err error
	if s.offline, err = (answer.Answerer{DB: db}).OfflineFrom(ctx, s.plan, s.sellers); err != nil {
		return nil, err
	}
	s.out.Question = s.question()
	first := s.firstStep()
	first.Question = s.out.Question
	s.done(first)
	said := s.brief()
	for left := MaxSteps - 1; left >= 0; left-- {
		choice, err := c.Next(ctx, said)
		if err != nil {
			return nil, err
		}
		if choice.Tool == toolReport {
			found, problem := s.check(choice.Input)
			if problem == "" || left == 0 || s.returned {
				if s.unread(found) != "" {
					return nil, ErrUnfinished // "no note says why" would claim more than was searched
				}
				s.write(found)
				return s.out, nil
			}
			s.returned = true
			said = "Not accepted: " + problem
		} else if said, err = s.run(ctx, choice); err != nil {
			return nil, err
		}
		said += fmt.Sprintf("\nSteps left: %d.", left)
		if left == 1 {
			said += " Use it to report."
		}
	}
	return nil, ErrUnfinished
}

func (s *search) done(step Step) {
	s.out.Steps = append(s.out.Steps, step)
	s.step(step)
}

// unread says what is left to search before a seller can be reported without a reason, or nothing:
// all notes from the days on which one could count, about the sellers and about the district.
func (s *search) unread(r reported) string {
	if len(s.searched[aboutDistrict]) == 0 {
		return "first search the notes about the district, without words."
	}
	for _, about := range []string{aboutSellers, aboutDistrict} {
		for _, name := range s.sellers {
			if _, found := r.sellers[name]; found {
				continue
			}
			from, to := s.window(name)
			for day := from; day <= to; day = addDays(day, 1) {
				if !s.searched[about][day] {
					return "before leaving out " + name + ", search the notes about the " + about + " from " + day + " to " + to + ", without words."
				}
			}
		}
	}
	return ""
}

// run does what the AI chose. A choice that cannot be done comes back to it in words.
func (s *search) run(ctx context.Context, c Choice) (said string, err error) {
	ctx, span := trace.Start(ctx, trace.Work, c.Tool, c.Input)
	defer func() {
		if err != nil {
			span.End(nil, trace.Error, err.Error())
		} else {
			span.End(said, trace.Normal, "")
		}
	}()
	switch c.Tool {
	case toolSearch:
		return s.searchNotes(ctx, c.Input)
	case toolMeasure:
		return s.measure(ctx, c.Input)
	}
	return "Not done: there is no such tool.", nil
}

func (s *search) searchNotes(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		About string  `json:"about"`
		From  string  `json:"from"`
		To    string  `json:"to"`
		Words *string `json:"words"`
	}
	if err := read(raw, &in); err != nil || in.About != aboutSellers && in.About != aboutDistrict {
		return "Not done: the input does not fit the tool.", nil
	}
	for _, day := range []string{in.From, in.To} {
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return "Not done: dates are written YYYY-MM-DD.", nil
		}
	}
	// YYYY-MM-DD sorts in date order.
	in.From, in.To = max(in.From, plan.FirstDay), min(in.To, plan.LastDay)
	if in.From > in.To {
		return "Not done: no notes exist for those dates.", nil
	}
	words := ""
	if in.Words != nil {
		words = *in.Words
	}
	nearby := in.About == aboutDistrict
	found, more, err := metrics.Notes(ctx, s.db, metrics.NoteSearch{Sellers: s.sellers, Nearby: nearby, From: in.From, To: in.To, Words: words}, mostNotes)
	if err != nil {
		return "", err
	}
	if words == "" && !more {
		for day := in.From; day <= in.To; day = addDays(day, 1) {
			s.searched[in.About][day] = true
		}
	}
	known := len(s.notes)
	var fresh []metrics.Note
	type shown struct {
		ID      int      `json:"note"`
		Written string   `json:"written"`
		From    string   `json:"from"`
		Sellers []string `json:"names,omitempty"`
		Title   string   `json:"title"`
		Text    string   `json:"text"`
	}
	list := []shown{}
	for _, n := range found {
		if _, ok := s.notes[n.ID]; !ok {
			fresh = append(fresh, n)
			s.notes[n.ID] = n
		}
		list = append(list, shown{n.ID, answer.Written(n.At), from(n), n.Sellers, n.Title, n.Body})
	}
	place := "the " + s.these(len(s.sellers))
	if nearby {
		place = s.place()
	}
	label := "Searched the notes for " + place + ", " + answer.Dates(in.From, in.To)
	if words != "" {
		label += ", with “" + strings.Join(strings.Fields(words), "” or “") + "”"
	}
	s.done(Step{Done: line(label), Found: line(countNotes(fresh, known > 0))})
	out, err := json.Marshal(list)
	if err != nil {
		return "", fmt.Errorf("write notes: %w", err)
	}
	said := "Notes: " + string(out)
	if more {
		said += "\nThere are more. Use fewer days, or words."
	}
	return said, nil
}

func (s *search) measure(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		Metric metrics.ID `json:"metric"`
		Of     answer.Of  `json:"of"`
	}
	if err := read(raw, &in); err != nil || metrics.Services(in.Metric) == nil || !slices.Contains(measures, in.Of) {
		return "Not done: the input does not fit the tool.", nil
	}
	rows, receipt, err := answer.Answerer{DB: s.db}.Compare(ctx, s.plan, in.Metric, in.Of, s.sellers)
	if errors.Is(err, answer.ErrNothing) {
		return "Not done: there is nothing to measure.", nil
	}
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(s.out.Receipts, func(r *answer.Receipt) bool { return r.ID == receipt.ID }) {
		s.out.Receipts = append(s.out.Receipts, receipt)
	}
	place := map[answer.Of]string{answer.OfSellers: " at the " + s.these(len(s.sellers)), answer.OfDistrict: " in " + s.place(), answer.OfNeighbours: " in the neighbouring districts"}[in.Of]
	var found answer.Line
	for i, r := range rows {
		if i > 0 {
			found = append(found, answer.Words(" "))
		}
		if len(rows) > 1 {
			found = append(append(found, r.Scope...), answer.Words(": "))
		}
		end := ". It barely changed."
		if r.Moved {
			end = ". It changed."
		}
		found = append(found, r.After, answer.Words(" against "), r.Before, answer.Words(end))
	}
	if in.Of == answer.OfDistrict || in.Of == answer.OfSellers && len(rows) == 1 {
		s.measured[in.Metric] = rows[0]
	}
	done := line("Checked " + strings.ToLower(rows[0].Topic[:1]) + rows[0].Topic[1:] + place)
	s.done(Step{Done: done, Found: found})
	return done.String() + ": " + found.String(), nil
}
