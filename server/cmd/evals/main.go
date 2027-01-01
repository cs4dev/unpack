// Command evals asks the real AI all test questions, compares the replies with the known answers,
// and saves the results for the test page. It exits with an error when the run may not ship.
package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"unpack/internal/ask"
	"unpack/internal/config"
	"unpack/internal/evals"
	"unpack/internal/metrics"
	"unpack/internal/plan"
	"unpack/internal/sample"
	"unpack/internal/store"
	"unpack/internal/store/questions"
	"unpack/internal/why"
)

//go:embed cases.json
var casesJSON []byte

const atOnce = 5 // questions asked at the same time

func main() {
	if err := run(); err != nil {
		slog.Error("evals", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ifChanged := flag.Bool("if-changed", false, "do nothing when the last run tested this version and may ship")
	load := flag.Bool("load", false, "load the full data set first when it is not there (CI)")
	out := flag.String("out", "internal/evals/latest.json", "where to save the results")
	record := flag.String("record", "", "only save the steps of a search for each example question to this file")
	flag.Parse()

	last, err := read(*out)
	if err != nil {
		return err
	}
	version := behavior()
	if *ifChanged && last != nil && last.Behavior == version && last.Ships {
		slog.Info("nothing that the evals test has changed", "last run", last.RanAt)
		return nil
	}
	set, err := sample.New("full")
	if err != nil {
		return err
	}
	cases, err := readCases(casesJSON, set.AnswerKey())
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var missing *sample.Set
	if *load {
		missing = set
	}
	service, done, err := open(ctx, missing)
	if err != nil {
		return err
	}
	defer done()
	if *record != "" {
		return saveSteps(ctx, service, cases, *record)
	}

	results := make([]outcome, len(cases))
	var wg sync.WaitGroup
	free := make(chan struct{}, atOnce)
	for i, c := range cases {
		free <- struct{}{}
		wg.Go(func() {
			results[i] = try(ctx, service, c)
			<-free
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("stopped, nothing saved: %w", err)
	}
	r := summarize(cases, results, last)
	r.RanAt, r.Model, r.Behavior = time.Now().UTC().Truncate(time.Second), ask.Model, version
	for _, c := range r.Cases {
		if !c.Passed {
			slog.Warn("failed", "question", c.Question, "why", c.Note)
		}
	}
	for _, g := range r.Groups {
		slog.Info(g.Name, "passed", g.Passed, "of", g.Total, "needed", g.Needed)
	}
	slog.Info("run finished", "passed", r.Passed, "of", r.Total, "half_ms", r.HalfMS, "95%_ms", r.MostMS, "average_nanousd", r.CostNanoUSD)
	text, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return fmt.Errorf("save results: %w", err)
	}
	if err := os.WriteFile(*out, append(text, '\n'), 0o644); err != nil {
		return fmt.Errorf("save results: %w", err)
	}
	if !r.Ships {
		return errors.New("too many failures: this version may not ship")
	}
	return nil
}

// behavior names the version under test: how the AI is asked, and the questions.
func behavior() string {
	sum := sha256.Sum256(casesJSON)
	return ask.Behavior() + "-" + hex.EncodeToString(sum[:4])
}

func read(file string) (*evals.Run, error) {
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the last run: %w", err)
	}
	var last *evals.Run
	if err := json.Unmarshal(raw, &last); err != nil {
		return nil, fmt.Errorf("read the last run: %w", err)
	}
	return last, nil
}

// open prepares the same service as the web server. The known answers belong to the full set,
// which is loaded from missing when that is given and the database does not have it.
func open(ctx context.Context, missing *sample.Set) (s *ask.Service, done func(), err error) {
	key := config.AnthropicKey()
	if key == "" {
		return nil, nil, errors.New("ANTHROPIC_API_KEY is not set")
	}
	url, err := config.DatabaseURL()
	if err != nil {
		return nil, nil, fmt.Errorf("read settings: %w", err)
	}
	owner, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, nil, fmt.Errorf("open database: %w", err)
	}
	defer owner.Close()
	if url, err = config.ReaderURL(); err != nil {
		return nil, nil, fmt.Errorf("read settings: %w", err)
	}
	name, version, err := store.Loaded(ctx, owner, store.Schema)
	if err != nil {
		return nil, nil, err
	}
	if name != "full" || version != store.Version {
		if missing == nil {
			return nil, nil, errors.New("the full data set is not loaded: go run -C server ./cmd/generate -set full")
		}
		if err := store.SetReader(ctx, owner, url); err != nil {
			return nil, nil, err
		}
		if err := store.Load(ctx, owner, missing, store.Schema); err != nil {
			return nil, nil, err
		}
	}
	reader, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, nil, fmt.Errorf("open database as the reading user: %w", err)
	}
	return &ask.Service{DB: reader, Planner: ask.NewPlanner(key)}, reader.Close, nil
}

// planOf is the question behind a search, without the AI: why did orders change in that week?
func planOf(c testCase) plan.Plan {
	return plan.Plan{Kind: plan.Explain, Metric: metrics.CompletedOrders, Service: c.story.Service, District: c.story.District,
		Dates:   &plan.Range{From: c.story.Week, To: weekEnd(c.story.Week)},
		Compare: &plan.Range{From: c.story.CompareWeek, To: weekEnd(c.story.CompareWeek)}}
}

// saveSteps makes recorded.json. It records only searches that found the known reasons.
func saveSteps(ctx context.Context, s *ask.Service, cases []testCase, file string) error {
	out := map[string][]why.Choice{}
	for id, story := range map[string]int{"tampines-food-orders": 1, "woodlands-grocery-orders": 2} {
		for _, c := range cases {
			if c.Group != "why" || c.Story != story {
				continue
			}
			r, steps, _, err := s.TryWhy(ctx, planOf(c))
			if err != nil {
				return fmt.Errorf("record %s: %w", id, err)
			}
			if graded := grade(c, outcome{why: r}); !graded.Passed {
				return fmt.Errorf("record %s: %s", id, graded.Note)
			}
			out[id] = steps
		}
	}
	text, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("save steps: %w", err)
	}
	return os.WriteFile(file, append(text, '\n'), 0o644)
}

func try(ctx context.Context, s *ask.Service, c testCase) outcome {
	start := time.Now()
	var o outcome
	var calls []questions.Call
	if c.Group == "why" {
		o.why, _, calls, o.err = s.TryWhy(ctx, planOf(c))
	} else {
		o.reply, o.plan, calls, o.err = s.Try(ctx, c.Question, c.Before)
	}
	o.took = time.Since(start)
	if o.err != nil {
		slog.Error("no reply", "question", c.Question, "error", o.err)
	}
	for _, call := range calls {
		o.cost += call.CostNanoUSD
	}
	if c.Group == "why" {
		slog.Info("search", "question", c.Question, "ms", o.took.Milliseconds(), "calls", len(calls), "nanousd", o.cost)
	}
	return o
}
