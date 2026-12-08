package dqrulebench

import "testing"

func TestDemoFixtureExposesMatchAndConflict(t *testing.T) {
	bench := newDemoBench("", `^1[3-9]\d{9}$`)
	res, err := bench.Rehearse(RehearseRequest{})
	if err != nil {
		t.Fatal(err)
	}

	conflicts := map[string]bool{}
	matchedExpectations := 0
	errorExpectationMet := false
	for _, c := range res.Cells {
		key := c.SampleID + "/" + c.RuleID
		if c.Conflict {
			conflicts[key] = true
		}
		if c.Match != nil && *c.Match {
			matchedExpectations++
		}
		if c.SampleID == "s09" && c.RuleID == "r_age_range" {
			if c.Status == CellError && c.ExpectedErr {
				errorExpectationMet = true
			}
		}
	}

	if len(conflicts) != 1 || !conflicts["s04/r_name_too_long"] {
		t.Fatalf("want exactly the deliberate s04 boundary conflict, got %v", conflicts)
	}
	if matchedExpectations < 20 {
		t.Fatalf("expected many matching explicit expectations, got %d", matchedExpectations)
	}
	if !errorExpectationMet {
		t.Fatal("s09/r_age_range expected error was not matched")
	}
}

func TestDemoExpectationsDoNotChangeIncrementalCounts(t *testing.T) {
	bench := newDemoBench("", `^1[3-9]\d{9}$`)
	if _, err := bench.Rehearse(RehearseRequest{}); err != nil {
		t.Fatal(err)
	}
	rep, err := bench.SetRuleEnabledAndRecompute("r_phone_bad", false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.RecomputedCells != 28 || rep.PreservedCells != 70 || !rep.UnrelatedKept {
		t.Fatalf("incremental counts drifted with expectations: %+v", rep)
	}
	for _, c := range bench.CachedCells() {
		if c.Status == CellDisabled && c.Conflict {
			t.Fatalf("disabled cell %s/%s must not be marked conflict", c.SampleID, c.RuleID)
		}
	}
}
