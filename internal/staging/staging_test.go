package staging

import (
	"path/filepath"
	"testing"
)

func TestCreateGetUpdate(t *testing.T) {
	s, _ := NewStore("")
	rec, err := s.Create(Record{TaskID: "task-1", SourceID: "src-1", Payload: map[string]any{"q": "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusDraft || rec.Rev != 1 {
		t.Fatalf("unexpected record: %+v", rec)
	}

	got, err := s.Get("task-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Payload["q"] != "a" {
		t.Fatal("payload not stored")
	}

	updated, err := s.UpdatePayload("task-1", map[string]any{"view": "cards"})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Rev != 2 || updated.Payload["view"] != "cards" || updated.Payload["q"] != "a" {
		t.Fatalf("update lost data: %+v", updated)
	}

	if _, err := s.Get("missing"); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDuplicateTaskRejected(t *testing.T) {
	s, _ := NewStore("")
	if _, err := s.Create(Record{TaskID: "t", SourceID: "s"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(Record{TaskID: "t", SourceID: "s2"}); err == nil {
		t.Fatal("duplicate task id should be rejected")
	}
}

func TestSourceDeletedOrphansAndResume(t *testing.T) {
	s, _ := NewStore("")
	if _, err := s.Create(Record{TaskID: "task-1", SourceID: "src-9", Payload: map[string]any{"sel": "row-3"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(Record{TaskID: "task-2", SourceID: "src-9"}); err != nil {
		t.Fatal(err)
	}

	n, err := s.MarkSourceDeleted("src-9")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("orphaned = %d, want 2", n)
	}

	// Records are retained with task identity and payload intact.
	rec, err := s.Get("task-1")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusOrphaned {
		t.Fatalf("status = %q, want orphaned", rec.Status)
	}
	if rec.Payload["sel"] != "row-3" {
		t.Fatal("orphaning must not drop payload")
	}

	resumed, err := s.Resume("task-1")
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Status != StatusResumed || resumed.ResumedAt == nil {
		t.Fatalf("resume failed: %+v", resumed)
	}
	if resumed.Payload["sel"] != "row-3" {
		t.Fatal("resume must preserve payload")
	}

	submitted, err := s.Submit("task-1")
	if err != nil {
		t.Fatal(err)
	}
	if submitted.Status != StatusSubmitted {
		t.Fatalf("status = %q, want submitted", submitted.Status)
	}

	// Submitted records are not re-orphaned by later source events.
	n2, _ := s.MarkSourceDeleted("src-9")
	if n2 != 1 {
		t.Fatalf("second orphan pass = %d, want 1 (task-2 only)", n2)
	}
}

func TestPersistenceAcrossStores(t *testing.T) {
	file := filepath.Join(t.TempDir(), "staging.json")

	s1, err := NewStore(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s1.Create(Record{TaskID: "t1", SourceID: "s1", Payload: map[string]any{"v": 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s1.MarkSourceDeleted("s1"); err != nil {
		t.Fatal(err)
	}

	s2, err := NewStore(file)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := s2.Get("t1")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusOrphaned || rec.Payload["v"].(float64) != 1 {
		t.Fatalf("persisted state wrong: %+v", rec)
	}

	resumed, err := s2.Resume("t1")
	if err != nil {
	t.Fatal(err)
	}
	if resumed.Status != StatusResumed {
		t.Fatal("resume after reload failed")
	}
}
