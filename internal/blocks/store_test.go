package blocks

import "testing"

func TestMoveRelocatesSubtreeAndKeepsRefsAndCollapse(t *testing.T) {
	store := NewStore(Sample())

	// Fold b1 so collapse state travels with the move.
	b1 := store.doc.Find("b1")
	b1.Collapsed = true

	// Move b2 (which has child b4) inside b5.
	if err := store.Move("b2", "b5", "inside"); err != nil {
		t.Fatalf("move returned error: %v", err)
	}

	b5 := store.doc.Find("b5")
	if len(b5.Children) != 1 || b5.Children[0] != "b2" {
		t.Fatalf("b5 children = %v, want [b2]", b5.Children)
	}
	b2 := store.doc.Find("b2")
	if b2 == nil || len(b2.Children) != 1 || b2.Children[0] != "b4" {
		t.Fatalf("b2 subtree not preserved: %+v", b2)
	}
	if store.doc.Find("b1").Collapsed != true {
		t.Fatal("collapse state must survive the move")
	}
	// Reference b3 -> b4 remains intact because ids are never rewritten.
	found := false
	for _, r := range store.doc.Refs {
		if r.From == "b3" && r.To == "b4" {
			found = true
		}
	}
	if !found {
		t.Fatal("reference must survive cross-level moves")
	}
}

func TestMoveRejectsCycleAndSelf(t *testing.T) {
	store := NewStore(Sample())
	if err := store.Move("b1", "b4", "inside"); err == nil {
		t.Fatal("moving an ancestor into its descendant must fail")
	}
	if err := store.Move("b1", "b1", "inside"); err == nil {
		t.Fatal("self move must fail")
	}
	if err := store.Move("ghost", "b1", "after"); err == nil {
		t.Fatal("moving a missing block must fail")
	}
}

func TestBatchConvertPreservesIdentity(t *testing.T) {
	store := NewStore(Sample())
	result := store.Convert([]string{"b2", "b4", "ghost"}, "quote")

	if len(result.CompletedIDs) != 2 {
		t.Fatalf("completed = %v, want 2 ids", result.CompletedIDs)
	}
	if len(result.NotCompleted) != 1 || result.NotCompleted[0].ID != "ghost" {
		t.Fatalf("notCompleted = %+v, want explicit ghost entry", result.NotCompleted)
	}
	b2 := store.doc.Find("b2")
	if b2.Type != "quote" {
		t.Fatalf("b2 type = %q, want quote", b2.Type)
	}
	if b2.ID != "b2" || b2.Text != "目标与范围" || len(b2.Children) != 1 {
		t.Fatal("identity (id, text, children) must be preserved")
	}
	if result := store.Convert([]string{"b2"}, "nope"); len(result.CompletedIDs) != 0 {
		t.Fatal("unsupported type must convert nothing")
	}
}

func TestDeleteParentParksSubtreeInPending(t *testing.T) {
	store := NewStore(Sample())
	result := store.Delete("b1")

	if store.doc.Has("b1") {
		t.Fatal("parent block should be removed")
	}
	if store.doc.Has("b2") || store.doc.Has("b4") {
		t.Fatal("descendants must leave the live tree")
	}
	pending := store.Pending()
	pendingIDs := map[string]bool{}
	for _, b := range pending {
		pendingIDs[b.ID] = true
	}
	for _, want := range []string{"b1", "b2", "b4", "b3"} {
		if !pendingIDs[want] {
			t.Fatalf("pending missing %q; got %v", want, pending)
		}
	}
	if len(result.NotCompleted) != 0 {
		t.Fatalf("unexpected unfinished items: %+v", result.NotCompleted)
	}

	if err := store.Restore("b2"); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if !store.doc.Has("b2") || !store.doc.Has("b4") {
		t.Fatal("restore must bring the subtree back")
	}
}

func TestFilteredEmptyIsNotError(t *testing.T) {
	store := NewStore(Sample())
	matched, _ := store.Filtered("zzz-no-match", "")
	if len(matched) != 0 {
		t.Fatalf("expected zero matches, got %d", len(matched))
	}
	matched, _ = store.Filtered("", "todo")
	if len(matched) != 0 {
		t.Fatalf("todo exists only as a child, root filter should be empty")
	}
}
