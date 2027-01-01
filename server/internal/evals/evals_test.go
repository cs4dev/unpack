package evals

import "testing"

// The results in the repository are of a full run that is good enough to ship.
func TestLatest(t *testing.T) {
	run, err := Latest()
	if err != nil || run == nil {
		t.Fatalf("no run: %v", err)
	}
	passed, seenPass, ids := 0, false, map[string]bool{}
	for _, c := range run.Cases {
		if c.Passed {
			passed++
			seenPass = true
		} else if seenPass {
			t.Errorf("%s failed, but comes after one that passed", c.ID)
		}
		if ids[c.ID] || len(c.Rows) == 0 || c.Passed != (c.Note == "") {
			t.Errorf("%s is incomplete or twice there", c.ID)
		}
		ids[c.ID] = true
	}
	if len(run.Cases) != 60 || run.Total != 60 || run.Passed != passed || !run.Ships {
		t.Errorf("%d cases, %d of %d passed, ships: %v", len(run.Cases), run.Passed, run.Total, run.Ships)
	}
}
