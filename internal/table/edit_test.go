package table

import (
	"errors"
	"testing"
)

func TestBatchEditAllSuccessClearsSelectionAndRecomputes(t *testing.T) {
	s := newTestStore(t)
	if err := s.SetSelection([]string{"r1-1-1", "r1-1-2"}, true); err != nil {
		t.Fatal(err)
	}
	res, err := s.BatchEdit([]BatchItem{
		{RecordID: "r1-1-1", Values: map[string]any{"amount": 25.0}},
		{RecordID: "r1-1-2", Values: map[string]any{"amount": 35.0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failed) != 0 || len(res.Applied) != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	for _, id := range []string{"r1-1-1", "r1-1-2"} {
		if r, _ := s.get(id); r.Selected {
			t.Fatalf("%s should be unselected after success", id)
		}
	}
	// r1-1 subtree: 50 + 25 + 35 = 110; r1 total 250.
	if got := total(t, s, "r1-1", "amount"); got != 110 {
		t.Fatalf("r1-1 = %v, want 110", got)
	}
	if got := total(t, s, "r1", "amount"); got != 250 {
		t.Fatalf("r1 = %v, want 250", got)
	}
	// Unrelated branch untouched.
	if got := total(t, s, "r2", "amount"); got != 340 {
		t.Fatalf("r2 = %v, want 340", got)
	}
}

func TestBatchEditPartialFailureKeepsOnlyFailedSelected(t *testing.T) {
	s := newTestStore(t)
	if err := s.SetSelection([]string{"r1-1-1", "r1-1-2"}, true); err != nil {
		t.Fatal(err)
	}
	res, err := s.BatchEdit([]BatchItem{
		{RecordID: "r1-1-1", Values: map[string]any{"amount": 25.0}},
		{RecordID: "r1-1-2", Refs: []string{"ghost"}},
		{RecordID: "missing", Values: map[string]any{"amount": 1.0}},
	})
	if err != nil {
		t.Fatalf("partial failure is reported in result, not error: %v", err)
	}
	if len(res.Failed) != 2 {
		t.Fatalf("want 2 failures, got %+v", res.Failed)
	}
	// Nothing applied: valid item must not have changed either.
	if v, _ := numericValue(mustGet(t, s, "r1-1-1"), "amount"); v != 20 {
		t.Fatalf("valid item applied despite failed batch, amount=%v", v)
	}
	// Only failed items remain selected; successful item is deselected.
	if !mustGet(t, s, "r1-1-2").Selected {
		t.Fatal("r1-1-2 should stay selected")
	}
	if mustGet(t, s, "r1-1-1").Selected {
		t.Fatal("r1-1-1 should be deselected; it was not a failure")
	}
}

func TestUndoAfterBatchRestoresValuesAndHierarchy(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Move(MoveRequest{RecordID: "r1-2", NewParentID: "r2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BatchEdit([]BatchItem{
		{RecordID: "r1-1-1", Values: map[string]any{"amount": 99.0}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if v, _ := numericValue(mustGet(t, s, "r1-1-1"), "amount"); v != 20 {
		t.Fatalf("batch not undone: %v", v)
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if r := mustGet(t, s, "r1-2"); r.ParentID != "r1" {
		t.Fatalf("hierarchy not restored after second undo: %q", r.ParentID)
	}
}

func TestSkipRequiresReasonAndIsRecorded(t *testing.T) {
	s := newTestStore(t)
	if err := s.Skip("r1-1-1", ""); !errors.Is(err, ErrSkipNoReason) {
		t.Fatalf("want ErrSkipNoReason, got %v", err)
	}
	if err := s.Skip("r1-1-1", "缺少财务凭证，跳过"); err != nil {
		t.Fatal(err)
	}
	r := mustGet(t, s, "r1-1-1")
	if r.SkipReason == "" || r.Selected {
		t.Fatalf("skip state wrong: %+v", r)
	}
}

func TestCancelBlocksFurtherMutationsUntilResume(t *testing.T) {
	s := newTestStore(t)
	s.Cancel()
	if !s.Cancelled() {
		t.Fatal("cancelled flag not set")
	}
	if _, err := s.Move(MoveRequest{RecordID: "r1-1", NewParentID: "r2"}); !errors.Is(err, ErrTaskCancelled) {
		t.Fatalf("want ErrTaskCancelled, got %v", err)
	}
	if _, err := s.BatchEdit([]BatchItem{{RecordID: "r1-1-1", Values: map[string]any{"amount": 1.0}}}); !errors.Is(err, ErrTaskCancelled) {
		t.Fatalf("want ErrTaskCancelled, got %v", err)
	}
	if err := s.Skip("r1-1-1", "x"); !errors.Is(err, ErrTaskCancelled) {
		t.Fatalf("want ErrTaskCancelled, got %v", err)
	}
	// Existing data remains intact while cancelled.
	if got := total(t, s, "r1", "amount"); got != 240 {
		t.Fatalf("data changed after cancel: %v", got)
	}
	s.Resume()
	if _, err := s.Move(MoveRequest{RecordID: "r1-1", NewParentID: "r2"}); err != nil {
		t.Fatalf("move after resume failed: %v", err)
	}
}

func TestSessionsAreIsolated(t *testing.T) {
	a := newTestStore(t)
	b := newTestStore(t)
	if _, err := a.Move(MoveRequest{RecordID: "r1-2", NewParentID: "r2"}); err != nil {
		t.Fatal(err)
	}
	if r := mustGet(t, b, "r1-2"); r.ParentID != "r1" {
		t.Fatalf("session B leaked mutation from A: %q", r.ParentID)
	}
	if got := total(t, b, "r1", "amount"); got != 240 {
		t.Fatalf("session B aggregates leaked: %v", got)
	}
}

func mustGet(t *testing.T, s *Store, id string) *Record {
	t.Helper()
	r, ok := s.get(id)
	if !ok {
		t.Fatalf("record %s missing", id)
	}
	return r
}
