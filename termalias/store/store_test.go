package store

import (
	"path/filepath"
	"testing"

	"termalias/term"
)

func TestSaveIncrementsVersionAndCheckpointsAreImmutable(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	st := State{Groups: []term.ConflictGroup{{ID: "g1", Status: term.StatusPending}}}

	first, err := s.Save(st, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 {
		t.Fatalf("first version should be 1, got %d", first.Version)
	}
	cp, err := s.Checkpoint("cp1", "t1")
	if err != nil {
		t.Fatal(err)
	}

	first.Groups[0].Status = term.StatusMerged
	second, err := s.Save(first, "t2")
	if err != nil {
		t.Fatal(err)
	}
	if second.Version != 2 {
		t.Fatalf("second version should be 2, got %d", second.Version)
	}

	history, err := s.History()
	if err != nil || len(history) != 1 {
		t.Fatalf("expected one checkpoint, got %v err=%v", history, err)
	}
	if history[0].State.Group("g1").Status != term.StatusPending {
		t.Fatal("checkpoint snapshot must remain immutable after later saves")
	}
	if cp.State.Group("g1").Status != term.StatusPending {
		t.Fatal("returned checkpoint must retain original content")
	}
}
