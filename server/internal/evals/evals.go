// Package evals holds the results of the last full test run, as the test page shows them.
// cmd/evals makes them. This package must not know the answer key.
package evals

import (
	_ "embed"
	"encoding/json"
	"time"
)

// Run is one run of all test questions.
type Run struct {
	RanAt    time.Time `json:"ran_at"`
	Model    string    `json:"model"`
	Behavior string    `json:"behavior"` // ask.Behavior and the questions, to see if a run is out of date
	Passed   int       `json:"passed"`
	Total    int       `json:"total"`
	Before   *int      `json:"before,omitempty"` // passed in the run before
	Ships    bool      `json:"ships"`            // every group passed what it needs (SPEC §6)
	Groups   []Group   `json:"groups"`
	// Half of the answers took at most HalfMS, and 95% at most MostMS.
	HalfMS      int64  `json:"half_ms"`
	MostMS      int64  `json:"most_ms"`
	CostNanoUSD int64  `json:"cost_nanousd"` // average per question, in billionths of a dollar
	Cases       []Case `json:"cases"`        // failures first
}

// Group is one kind of test question.
type Group struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Passed int    `json:"passed"`
	Total  int    `json:"total"`
	Needed int    `json:"needed"`
	Before *int   `json:"before,omitempty"`
}

// Case is one test question. Note, Verdict and Comment explain a failure.
type Case struct {
	ID       string `json:"id"`
	Group    string `json:"group"`
	Question string `json:"question"`
	Passed   bool   `json:"passed"`
	Note     string `json:"note,omitempty"`
	Verdict  string `json:"verdict,omitempty"`
	Comment  string `json:"comment,omitempty"`
	Rows     []Row  `json:"rows,omitempty"`
}

// Row compares one part of the reply.
type Row struct {
	Label    string `json:"label"`
	Expected string `json:"expected"`
	Got      string `json:"got"`
	Wrong    bool   `json:"wrong"`
}

//go:embed latest.json
var latest []byte

// Latest is the last run, or nil if there is none.
func Latest() (run *Run, err error) {
	err = json.Unmarshal(latest, &run)
	return run, err
}
