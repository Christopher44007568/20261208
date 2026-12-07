package a11ysummary

import (
	"context"
	"strings"
	"testing"
	"time"
)

func announcerPayload(t *testing.T) (*Simulator, *Payload) {
	t.Helper()
	sim := NewSimulator()
	p, err := sim.Fetch(context.Background(), "v1", FetchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return sim, p
}

// Virtual scrolling recycles nodes; a recycled node must never be
// re-announced when it re-enters the viewport.
func TestRecycledNodesNotReannounced(t *testing.T) {
	_, p := announcerPayload(t)
	a := NewAnnouncer(SelectionState{CurrentGroupID: "g-north"}, 10*time.Millisecond)

	if !a.RenderNode("item-00001", "清单项 00001") {
		t.Fatal("first render should announce")
	}
	a.RecycleNode("item-00001")
	if a.RenderNode("item-00001", "清单项 00001") {
		t.Fatal("recycled node must not be re-announced")
	}
	if !a.RenderNode("item-00002", "清单项 00002") {
		t.Fatal("new node should announce")
	}
	if got := len(a.Log()); got != 2 {
		t.Fatalf("announcements = %d, want 2", got)
	}
	_ = p
}

// Batch selection changes only report the final merged result.
func TestBatchAnnouncesFinalResultOnly(t *testing.T) {
	_, p := announcerPayload(t)
	a := NewAnnouncer(SelectionState{CurrentGroupID: "g-north"}, 10*time.Millisecond)

	ops := []BatchOp{
		{Select: true, ItemID: "item-00001"},
		{Select: true, ItemID: "item-00002"},
		{Select: false, ItemID: "item-00002"},
		{Select: true, ItemID: "item-00401"},
	}
	s := a.ApplyBatch(p, ops)
	if s.SelectedTotal != 2 {
		t.Errorf("selectedTotal = %d, want 2", s.SelectedTotal)
	}
	if got := len(a.Log()); got != 1 {
		t.Fatalf("announcements = %d, want 1 (final result only)", got)
	}
	if a.Log()[0].Kind != "batch" {
		t.Errorf("kind = %q, want batch", a.Log()[0].Kind)
	}
}

// Fast scrolling announces only the final resting group and its counts.
func TestFastScrollAnnouncesFinalGroupOnly(t *testing.T) {
	_, p := announcerPayload(t)
	a := NewAnnouncer(SelectionState{CurrentGroupID: "g-north"}, 30*time.Millisecond)

	a.ScrollTo(p, "g-east")
	a.ScrollTo(p, "g-south")
	a.ScrollTo(p, "g-southwest")
	a.FlushScroll(p)

	log := a.Log()
	if len(log) != 1 {
		t.Fatalf("announcements = %d, want 1", len(log))
	}
	if !strings.Contains(log[0].Text, "当前分组：西南分组") {
		t.Errorf("announcement = %q, want final group 西南分组", log[0].Text)
	}
	if a.State().CurrentGroupID != "g-southwest" {
		t.Errorf("currentGroupId = %q", a.State().CurrentGroupID)
	}
}

// Clearing the selection preserves the focus record.
func TestClearSelectionPreservesFocus(t *testing.T) {
	_, p := announcerPayload(t)
	state := SelectionState{
		CurrentGroupID: "g-north",
		SelectedIDs:    []string{"item-00001", "item-00401"},
		ExcludedIDs:    []string{"item-00402"},
		FocusItemID:    "item-00401",
	}
	a := NewAnnouncer(state, 10*time.Millisecond)

	s := a.ClearSelection(p)
	if s.SelectedTotal != 0 || s.ExcludedTotal != 0 {
		t.Errorf("totals = %d/%d, want 0/0", s.SelectedTotal, s.ExcludedTotal)
	}
	if got := a.State().FocusItemID; got != "item-00401" {
		t.Errorf("focusItemId = %q, want preserved item-00401", got)
	}
	if !strings.Contains(s.Announcement, "无排除项") {
		t.Errorf("announcement = %q", s.Announcement)
	}
}

// Summaries are computed over the full selection set even though only
// visible nodes are rendered.
func TestSummaryUsesFullSelectionBeyondViewport(t *testing.T) {
	_, p := announcerPayload(t)
	a := NewAnnouncer(SelectionState{CurrentGroupID: "g-north"}, 10*time.Millisecond)

	// Only two visible nodes rendered; selection spans the whole dataset.
	a.RenderNode("item-00001", "清单项 00001")
	a.RenderNode("item-00002", "清单项 00002")
	s := a.ApplyBatch(p, []BatchOp{
		{Select: true, ItemID: "item-00001"},
		{Select: true, ItemID: "item-01201"},
		{Select: true, ItemID: "item-02400"},
	})
	if s.SelectedTotal != 3 {
		t.Errorf("selectedTotal = %d, want 3 from the full set", s.SelectedTotal)
	}
	if !strings.Contains(s.Announcement, "跨 6 个分组共已选 3 项") {
		t.Errorf("announcement = %q", s.Announcement)
	}
}
