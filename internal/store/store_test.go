package store

import (
	"encoding/json"
	"testing"
)

func TestBatchNotesAreScopedAndAppendOnly(t *testing.T) {
	s := New()
	first, err := s.AddNotes(BatchRequest{
		Left: "v1", Right: "v2", Text: "续费金额需要复核", Kind: "review", Author: "审核员",
		Targets: []Target{
			{EntityID: "E-1002", ColumnKey: "amount"},
			{EntityID: "E-1002", ColumnKey: "status"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Created) != 2 {
		t.Fatalf("expected two notes, got %d", len(first.Created))
	}

	second, err := s.AddNotes(BatchRequest{
		Left: "v1", Right: "v2", Text: "确认负责人交接", Kind: "note",
		Targets: []Target{{EntityID: "E-1002", ColumnKey: "amount"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Created) != 1 {
		t.Fatalf("expected one appended note, got %d", len(second.Created))
	}

	other, err := s.AddNotes(BatchRequest{
		Left: "v2", Right: "v3", Text: "发布前版本备注", Kind: "release",
		Targets: []Target{{EntityID: "E-1002", ColumnKey: "amount"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The same entity/cell in another version pair is a different target.
	if other.Created[0].ID == second.Created[0].ID {
		t.Fatal("notes from different scopes must not be reused")
	}

	v1v2, err := s.Notes("v1", "v2")
	if err != nil {
		t.Fatal(err)
	}
	if len(v1v2) != 3 {
		t.Fatalf("v1→v2 notes were overwritten: %d", len(v1v2))
	}
	v2v3, err := s.Notes("v2", "v3")
	if err != nil {
		t.Fatal(err)
	}
	if len(v2v3) != 1 {
		t.Fatalf("v2→v3 notes were overwritten: %d", len(v2v3))
	}
}

func TestBatchNotesDeduplicateSameIdempotencyKey(t *testing.T) {
	s := New()
	req := BatchRequest{
		Left: "v1", Right: "v2", Text: "同一次批量提交", IdempotencyKey: "batch-1",
		Targets: []Target{{EntityID: "E-1001", ColumnKey: "amount"}},
	}
	one, err := s.AddNotes(req)
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.AddNotes(req)
	if err != nil {
		t.Fatal(err)
	}
	if !two.Deduplicated {
		t.Fatal("repeat submission should be reported as deduplicated")
	}
	if len(two.Created) != 1 || two.Created[0].ID != one.Created[0].ID {
		t.Fatal("repeat submission created a duplicate note")
	}
	notes, _ := s.Notes("v1", "v2")
	if len(notes) != 1 {
		t.Fatalf("expected one stored note, got %d", len(notes))
	}
}

func TestLayoutIsRestoredPerVersionPair(t *testing.T) {
	s := New()
	stateA := json.RawMessage(`{"filters":{"statuses":["changed"]},"pinnedRows":["E-1003"],"pinnedColumns":["amount"]}`)
	stateB := json.RawMessage(`{"filters":{"statuses":["only-right"]},"pinnedRows":["E-1013"]}`)
	if _, err := s.PutLayout("v1", "v2", stateA); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutLayout("v2", "v3", stateB); err != nil {
		t.Fatal(err)
	}
	gotA, ok, err := s.Layout("v1", "v2")
	if err != nil || !ok {
		t.Fatalf("layout A missing: %v %v", ok, err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(gotA.State, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["pinnedRows"].([]any)[0] != "E-1003" {
		t.Fatalf("unexpected layout: %s", gotA.State)
	}
	gotB, ok, _ := s.Layout("v2", "v3")
	if !ok || string(gotB.State) != string(stateB) {
		t.Fatal("pairs must keep separate layout combinations")
	}
}

func TestSavedViewLifecycle(t *testing.T) {
	s := New()
	state := json.RawMessage(`{"pinnedRows":["E-1002"],"filters":{"search":"云杉"}}`)
	view, err := s.CreateView("续费复核", "v2", "v3", state)
	if err != nil {
		t.Fatal(err)
	}
	views := s.Views()
	if len(views) != 1 || views[0].Name != "续费复核" {
		t.Fatalf("unexpected views %+v", views)
	}
	if err := s.DeleteView(view.ID); err != nil {
		t.Fatal(err)
	}
	if len(s.Views()) != 0 {
		t.Fatal("view was not deleted")
	}
	if err := s.DeleteView("missing"); err != ErrNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestInvalidStoreInputs(t *testing.T) {
	s := New()
	if _, err := s.AddNotes(BatchRequest{Left: "v1", Right: "v1", Text: "x"}); err == nil {
		t.Fatal("same scope should fail")
	}
	if _, err := s.AddNotes(BatchRequest{Left: "v1", Right: "v2"}); err == nil {
		t.Fatal("empty targets should fail")
	}
	if _, err := s.PutLayout("v1", "v2", json.RawMessage(`[]`)); err == nil {
		t.Fatal("non-object layout should fail")
	}
}
