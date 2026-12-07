package review

import (
	"errors"
	"testing"
)

// flakySink fails on demand and records everything it applied, so tests can
// prove a failed merge leaves no half-written result behind.
type flakySink struct {
	fail    bool
	applied [][]Record
}

func (f *flakySink) Apply(records []Record) error {
	if f.fail {
		return errors.New("backend unavailable")
	}
	f.applied = append(f.applied, records)
	return nil
}

func confirmedStore(t *testing.T) *Store {
	t.Helper()
	s := NewStore()
	s.AddSource(Source{Name: "v1", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"age": "30"}},
	}})
	s.AddSource(Source{Name: "v2", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"age": "31"}},
	}})
	dec, _, err := s.Decide("u1", "age", "v2", s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyReceipt(Receipt{Epoch: s.Epoch(), OpID: dec.OpID, Success: true}); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFailedMergeWritesBackNothing(t *testing.T) {
	s := confirmedStore(t)
	sink := &flakySink{fail: true}

	if _, err := s.Merge(sink); err == nil {
		t.Fatal("merge against a failing sink must report failure")
	}
	if len(sink.applied) != 0 {
		t.Fatalf("failed merge applied %d batches", len(sink.applied))
	}
	if got := s.Merged(); len(got) != 0 {
		t.Fatalf("failed merge left half results behind: %+v", got)
	}

	// Once the backend recovers, the retried merge succeeds in full.
	sink.fail = false
	merged, err := s.Merge(sink)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged) != 1 || merged[0].Fields["age"] != "31" {
		t.Fatalf("retried merge wrong: %+v", merged)
	}
	if got := s.Merged(); len(got) != 1 || got[0].Fields["age"] != "31" {
		t.Fatalf("merged state wrong after retry: %+v", got)
	}
}

func TestMergedRecordsAreStableAcrossRetries(t *testing.T) {
	s := confirmedStore(t)
	first, err := s.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Merge(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(second) || first[0].Fields["age"] != second[0].Fields["age"] {
		t.Fatalf("merge result must stay stable across retries: %+v vs %+v", first, second)
	}
}
