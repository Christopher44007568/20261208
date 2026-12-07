package checkpoint

import (
	"errors"
	"path/filepath"
	"testing"

	"termalias/store"
	"termalias/term"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func stateWith(groupID string, status term.GroupStatus, version int, surfaces ...string) store.State {
	var aliases []term.Alias
	for _, surface := range surfaces {
		aliases = append(aliases, term.Alias{
			ConceptID: "c1", Module: "m1", Language: "en", Surface: surface,
		})
	}
	return store.State{
		Version: version,
		Groups: []term.ConflictGroup{{
			ID: groupID, ConceptID: "c1", Module: "m1", Language: "en",
			Status: status, Aliases: aliases,
		}},
	}
}

func TestRollbackPausedWithoutLaterCommit(t *testing.T) {
	s := newTestStore(t)
	st := stateWith("g1", term.StatusPending, 1, "Account", "acct")
	if _, err := s.Save(st, "t1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Checkpoint("cp", "t1"); err != nil {
		t.Fatal(err)
	}
	rb := New(s)
	_, _, err := rb.Rollback("cp", nil, true)
	var suspended *SuspendedError
	if !errors.As(err, &suspended) || suspended.Code != ReasonNoSubsequentCommit {
		t.Fatalf("expected no-subsequent-commit suspension, got %v", err)
	}
}

func TestRollbackComparesLaterCommitsAndRequiresForce(t *testing.T) {
	s := newTestStore(t)
	base := stateWith("g1", term.StatusPending, 1, "Account", "acct")
	if _, err := s.Save(base, "t1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Checkpoint("cp", "t1"); err != nil {
		t.Fatal(err)
	}
	merged := stateWith("g1", term.StatusMerged, 0, "Account", "acct")
	merged.Groups[0].Canonical = "Account"
	if _, err := s.Save(merged, "t2"); err != nil {
		t.Fatal(err)
	}

	rb := New(s)
	report, err := rb.Compare("cp")
	if err != nil {
		t.Fatal(err)
	}
	if report.SubsequentCommit != 1 || len(report.Diffs) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}

	_, _, err = rb.Rollback("cp", nil, false)
	var suspended *SuspendedError
	if !errors.As(err, &suspended) || suspended.Code != ReasonDivergentCommit {
		t.Fatalf("expected divergent suspension, got %v", err)
	}

	restored, _, err := rb.Rollback("cp", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Group("g1").Status != term.StatusPending {
		t.Fatal("forced rollback must restore checkpoint status")
	}
	if len(restored.Group("g1").Aliases) != 2 {
		t.Fatal("rollback must preserve original alias mappings")
	}
}

func TestRollbackPausedOnConcurrentTwoSidedChange(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Save(stateWith("g1", term.StatusPending, 1, "Account", "acct"), "t1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Checkpoint("cp", "t1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(stateWith("g1", term.StatusMerged, 0, "Account", "acct"), "t2"); err != nil {
		t.Fatal(err)
	}
	rb := New(s)
	pending := []PendingChange{{GroupID: "g1", Side: "worker-2", Summary: "edit"}}
	_, _, err := rb.Rollback("cp", pending, true)
	var suspended *SuspendedError
	if !errors.As(err, &suspended) || suspended.Code != ReasonConcurrentChange {
		t.Fatalf("expected concurrent-change suspension, got %v", err)
	}
}

func TestRollbackMissingCheckpoint(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Save(stateWith("g1", term.StatusPending, 1, "Account"), "t1"); err != nil {
		t.Fatal(err)
	}
	_, _, err := New(s).Rollback("nope", nil, true)
	var suspended *SuspendedError
	if !errors.As(err, &suspended) || suspended.Code != ReasonCheckpointMissing {
		t.Fatalf("expected checkpoint-missing suspension, got %v", err)
	}
}
