package table

import (
	"errors"
	"sync"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	return NewStore(DefaultColumns(), SeedRecords())
}

func total(t *testing.T, s *Store, id, key string) float64 {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.aggs[aggKey{id, key}].Total
}

func TestInitialAggregatesIncludeFullSubtree(t *testing.T) {
	s := newTestStore(t)
	// r1: 100 + 50 + 20 + 30 + 40 = 240
	if got := total(t, s, "r1", "amount"); got != 240 {
		t.Fatalf("r1 total = %v, want 240", got)
	}
	// r1-1: 50 + 20 + 30 = 100
	if got := total(t, s, "r1-1", "amount"); got != 100 {
		t.Fatalf("r1-1 total = %v, want 100", got)
	}
	// r2: 200 + 80 + 60 = 340
	if got := total(t, s, "r2", "amount"); got != 340 {
		t.Fatalf("r2 total = %v, want 340", got)
	}
}

func TestMoveRecomputesOnlyAffectedBranches(t *testing.T) {
	s := newTestStore(t)
	before := total(t, s, "r2", "amount")

	res, err := s.Move(MoveRequest{RecordID: "r1-2", NewParentID: "r2"})
	if err != nil {
		t.Fatalf("move: %v", err)
	}

	// Old branch loses 40, new branch gains it.
	if got := total(t, s, "r1", "amount"); got != 200 {
		t.Fatalf("r1 after move = %v, want 200", got)
	}
	if got := total(t, s, "r2", "amount"); got != before+40 {
		t.Fatalf("r2 after move = %v, want %v", got, before+40)
	}
	// Moved node's own subtree total is unchanged.
	if got := total(t, s, "r1-2", "amount"); got != 40 {
		t.Fatalf("moved total = %v, want 40", got)
	}
	// Only affected nodes were recomputed.
	if !contains(res.Affected, "r1") || !contains(res.Affected, "r2") ||
		!contains(res.Affected, "r1-2") {
		t.Fatalf("affected set wrong: %v", res.Affected)
	}
	if contains(res.Affected, "r2-1") {
		t.Fatalf("unrelated sibling r2-1 should not be recomputed: %v", res.Affected)
	}
}

func TestMoveRejectsCycleAndLeavesStructureIntact(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Move(MoveRequest{RecordID: "r1", NewParentID: "r1-1"})
	if !errors.Is(err, ErrCycle) {
		t.Fatalf("want ErrCycle, got %v", err)
	}
	if r, _ := s.get("r1"); r.ParentID != "" {
		t.Fatalf("r1 parent changed after failed move: %q", r.ParentID)
	}
	if got := total(t, s, "r1", "amount"); got != 240 {
		t.Fatalf("aggregate changed after failed move: %v", got)
	}
}

func TestMoveBadParentRollsBack(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Move(MoveRequest{RecordID: "r1-1", NewParentID: "ghost"})
	if !errors.Is(err, ErrBadParent) {
		t.Fatalf("want ErrBadParent, got %v", err)
	}
	if r, _ := s.get("r1-1"); r.ParentID != "r1" {
		t.Fatalf("half-move detected, parent = %q", r.ParentID)
	}
}

func TestMoveUpdatesPathsAndKeepsReferencesResolvable(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Move(MoveRequest{RecordID: "r1-1-1", NewParentID: "r2-2"}); err != nil {
		t.Fatalf("move: %v", err)
	}
	view := s.View()
	wantPath := "r2/r2-2/r1-1-1"
	if view.Paths["r1-1-1"] != wantPath {
		t.Fatalf("path = %q, want %q", view.Paths["r1-1-1"], wantPath)
	}
	// r1-1-1 still references r2-1 and that target still exists.
	if err := checkReferences(toMap(view.Records)); err != nil {
		t.Fatalf("reference broken after move: %v", err)
	}
}

func TestUndoRestoresHierarchyAndAggregates(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Move(MoveRequest{RecordID: "r1-2", NewParentID: "r2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.get("r1-2"); r.ParentID != "r1" {
		t.Fatalf("undo did not restore parent: %q", r.ParentID)
	}
	if got := total(t, s, "r1", "amount"); got != 240 {
		t.Fatalf("undo aggregate = %v, want 240", got)
	}
	if got := total(t, s, "r2", "amount"); got != 340 {
		t.Fatalf("undo aggregate = %v, want 340", got)
	}
}

func TestSelectionSurvivesCollapseSemantics(t *testing.T) {
	s := newTestStore(t)
	// Select a deep child, then "collapse" its parent: collapsing is view-only,
	// the model is never told to clear selection.
	if err := s.SetSelection([]string{"r1-1-1", "r1-1-2"}, true); err != nil {
		t.Fatal(err)
	}
	// Any unrelated read/move simulates re-render after collapse.
	if _, err := s.Move(MoveRequest{RecordID: "r2-2", NewParentID: "r2-1"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"r1-1-1", "r1-1-2"} {
		r, ok := s.get(id)
		if !ok || !r.Selected {
			t.Fatalf("selection of %s lost after collapse/move", id)
		}
	}
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

func toMap(rs []*Record) map[string]*Record {
	m := map[string]*Record{}
	for _, r := range rs {
		m[r.ID] = r
	}
	return m
}

func TestHiddenRowsStillParticipateInAggregates(t *testing.T) {
	s := newTestStore(t)
	// The backend has no concept of a frontend filter: aggregation walks the
	// full tree every time. Simulate editing a row that the UI would hide and
	// confirm ancestors still include its weight.
	if _, err := s.BatchEdit([]BatchItem{
		{RecordID: "r1-1-2", Values: map[string]any{"amount": 130.0}},
	}); err != nil {
		t.Fatal(err)
	}
	if got := total(t, s, "r1", "amount"); got != 340 {
		t.Fatalf("hidden row excluded from aggregate: got %v, want 340", got)
	}
	if got := total(t, s, "r1-1", "amount"); got != 200 {
		t.Fatalf("hidden row excluded from parent aggregate: got %v, want 200", got)
	}
}

func TestConcurrentMovesAreSerialized(t *testing.T) {
	s := newTestStore(t)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			target := "r2"
			if i%2 == 0 {
				target = "r1"
			}
			_, _ = s.Move(MoveRequest{RecordID: "r1-2", NewParentID: target})
		}(i)
	}
	wg.Wait()
	// No half-moved state: exactly one parent, aggregates internally consistent.
	r, _ := s.get("r1-2")
	if r.ParentID != "r1" && r.ParentID != "r2" {
		t.Fatalf("illegal parent after concurrent moves: %q", r.ParentID)
	}
	// Global total must always equal the sum of all self amounts.
	want := 0.0
	for _, rec := range s.View().Records {
		f, _ := numericValue(rec, "amount")
		want += f
	}
	roots := 0.0
	for _, rec := range s.View().Records {
		if rec.ParentID == "" {
			roots += total(t, s, rec.ID, "amount")
		}
	}
	if roots != want {
		t.Fatalf("root totals %v != global self sum %v", roots, want)
	}
}
