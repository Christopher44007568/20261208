package review

import (
	"errors"
	"testing"
)

func twoSourceStore() *Store {
	s := NewStore()
	s.AddSource(Source{Name: "v1", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"name": "alice", "age": "30"}},
		"u2": {PK: "u2", Fields: map[string]Value{"name": "bob"}},
	}})
	s.AddSource(Source{Name: "v2", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"name": "alice", "age": "31"}},
		"u3": {PK: "u3", Fields: map[string]Value{"name": "carol"}},
	}})
	return s
}

func findDiff(diffs []FieldDiff, pk, field string) *FieldDiff {
	for i := range diffs {
		if diffs[i].PK == pk && diffs[i].Field == field {
			return &diffs[i]
		}
	}
	return nil
}

func TestDiffAlignsByPrimaryKeyAndSource(t *testing.T) {
	diffs := twoSourceStore().Diff()

	if d := findDiff(diffs, "u1", "name"); d == nil || d.Status != StatusIdentical {
		t.Fatalf("u1/name should be identical, got %+v", d)
	}
	d := findDiff(diffs, "u1", "age")
	if d == nil || d.Status != StatusDifferent {
		t.Fatalf("u1/age should differ, got %+v", d)
	}
	if d.Values["v1"] != "30" || d.Values["v2"] != "31" {
		t.Fatalf("aligned values wrong: %+v", d.Values)
	}
}

func TestAddAndDeleteTogetherBecomeConflict(t *testing.T) {
	diffs := twoSourceStore().Diff()

	// u2 exists only in v1 (deleted in v2), u3 only in v2 (added in v2):
	// both are add-meets-delete and must surface as conflicts.
	if d := findDiff(diffs, "u2", "name"); d == nil || d.Status != StatusConflict {
		t.Fatalf("u2/name should be conflict, got %+v", d)
	}
	if d := findDiff(diffs, "u3", "name"); d == nil || d.Status != StatusConflict {
		t.Fatalf("u3/name should be conflict, got %+v", d)
	}
}

func TestMergeBlockedUntilConflictsResolved(t *testing.T) {
	s := twoSourceStore()
	if _, err := s.Merge(nil); err == nil {
		t.Fatal("merge with unresolved conflicts must fail")
	} else if !errors.Is(err, ErrConflictUnresolved) {
		t.Fatalf("expected conflict error, got %v", err)
	}
}

func TestMergeResolvesDecidedFields(t *testing.T) {
	s := NewStore()
	s.AddSource(Source{Name: "v1", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"age": "30"}},
	}})
	s.AddSource(Source{Name: "v2", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"age": "31"}},
	}})

	if _, _, err := s.Decide("u1", "age", "v2", s.Revision()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Merge(nil); err == nil {
		t.Fatal("merge must wait for the success receipt")
	}

	dec := s.Decisions()[0]
	if _, err := s.ApplyReceipt(Receipt{Epoch: s.Epoch(), OpID: dec.OpID, Success: true}); err != nil {
		t.Fatal(err)
	}
	merged, err := s.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 1 || merged[0].Fields["age"] != "31" {
		t.Fatalf("merged result wrong: %+v", merged)
	}
}
