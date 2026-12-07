package review

import (
	"errors"
	"testing"
)

func dependentStore() *Store {
	s := NewStore()
	s.AddSource(Source{Name: "v1", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"first": "Ada", "last": "Lovelace"}},
	}})
	s.AddSource(Source{Name: "v2", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"first": "Augusta", "last": "Lovelace"}},
	}})
	s.Derives("first", "displayName")
	return s
}

func TestPreviewImpactBeforeChoosingSide(t *testing.T) {
	s := dependentStore()

	impacts, err := s.PreviewImpact("u1", "first", "v2")
	if err != nil {
		t.Fatal(err)
	}
	if len(impacts) != 1 || impacts[0].Field != "displayName" {
		t.Fatalf("expected displayName impact, got %+v", impacts)
	}
	if impacts[0].After != "Augusta" {
		t.Fatalf("derived value should follow the chosen side, got %+v", impacts[0])
	}
	// Preview must not mutate: no decision may exist yet.
	if got := s.Decisions(); len(got) != 0 {
		t.Fatalf("preview leaked a decision: %+v", got)
	}
}

func TestDecideReturnsAffectedItems(t *testing.T) {
	s := dependentStore()
	_, impacts, err := s.Decide("u1", "first", "v2", s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	if len(impacts) != 1 || impacts[0].Field != "displayName" {
		t.Fatalf("merge of dependent field must report affected items, got %+v", impacts)
	}
}

func TestUndoLeavesOtherConfirmedFieldsIntact(t *testing.T) {
	s := NewStore()
	s.AddSource(Source{Name: "v1", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"a": "1", "b": "x"}},
	}})
	s.AddSource(Source{Name: "v2", Records: map[string]Record{
		"u1": {PK: "u1", Fields: map[string]Value{"a": "2", "b": "y"}},
	}})

	decA, _, err := s.Decide("u1", "a", "v2", s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	decB, _, err := s.Decide("u1", "b", "v1", s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []Decision{*decA, *decB} {
		if _, err := s.ApplyReceipt(Receipt{Epoch: s.Epoch(), OpID: d.OpID, Success: true}); err != nil {
			t.Fatal(err)
		}
	}

	// Undo only "a"; confirmed "b" must keep its snapshot untouched.
	if err := s.UndoDecision("u1", "a", s.Revision()); err != nil {
		t.Fatal(err)
	}
	var a, b *Decision
	for i, d := range s.Decisions() {
		switch d.Field {
		case "a":
			a = &s.Decisions()[i]
		case "b":
			b = &s.Decisions()[i]
		}
	}
	if a == nil || a.State != DecisionRevoked {
		t.Fatalf("a should be revoked, got %+v", a)
	}
	if b == nil || b.State != DecisionConfirmed || b.Value != "x" {
		t.Fatalf("undo of a must not break confirmed b, got %+v", b)
	}
}

func TestConcurrentEditsLoserGetsStaleRevision(t *testing.T) {
	s := dependentStore()
	base := s.Revision()
	if _, _, err := s.Decide("u1", "first", "v1", base); err != nil {
		t.Fatal(err)
	}
	// A second edit racing with the same base revision must fail loudly.
	if _, _, err := s.Decide("u1", "last", "v1", base); !errors.Is(err, ErrStaleRevision) {
		t.Fatalf("expected stale revision, got %v", err)
	}
}

func TestRetriedDecideIsIdempotent(t *testing.T) {
	s := dependentStore()
	first, _, err := s.Decide("u1", "first", "v2", s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	retry, _, err := s.Decide("u1", "first", "v2", s.Revision())
	if err != nil {
		t.Fatal(err)
	}
	if first.OpID != retry.OpID {
		t.Fatalf("retry must reuse op %q, got %q", first.OpID, retry.OpID)
	}
	if got := s.Decisions(); len(got) != 1 {
		t.Fatalf("retry must not duplicate decisions: %+v", got)
	}
}
