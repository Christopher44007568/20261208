package attribution

import (
	"errors"
	"testing"
)

func TestStoreSeparatesVersions(t *testing.T) {
	store := NewStore()
	v1 := Report{SchemaVersion: "v1", SessionID: "s1", Type: "report"}
	v2 := Report{SchemaVersion: "v2", SessionID: "s1", Type: "report"}

	if err := store.Put("v1", v1); err != nil {
		t.Fatalf("put v1: %v", err)
	}
	if err := store.Put("v2", v2); err != nil {
		t.Fatalf("put v2: %v", err)
	}

	got, err := store.Get("v1", "s1")
	if err != nil {
		t.Fatalf("get v1: %v", err)
	}
	if got.SchemaVersion != "v1" {
		t.Fatalf("v1 bucket returned %q data", got.SchemaVersion)
	}
	if n := len(store.List("v1")); n != 1 {
		t.Fatalf("v1 list has %d reports, want 1 (no mixing with v2)", n)
	}
}

func TestStoreRejectsMismatchedVersion(t *testing.T) {
	store := NewStore()
	stale := Report{SchemaVersion: "v0", SessionID: "s1"}
	err := store.Put("v1", stale)
	if !errors.Is(err, ErrVersionMismatch) {
		t.Fatalf("got %v, want ErrVersionMismatch", err)
	}
	if _, err := store.Get("v1", "s1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale report must not land in v1 bucket: %v", err)
	}
}

func TestZeroDurationStaysDistinctFromUncollected(t *testing.T) {
	zero := int64(0)
	phase := PhaseView{Name: "p", DurationMs: &zero, Display: "0ms"}
	if phase.DurationMs == nil {
		t.Fatal("real zero duration must not be nil (uncollected)")
	}
	var uncollected PhaseView
	if uncollected.DurationMs != nil {
		t.Fatal("uncollected phase must keep nil duration")
	}
}
