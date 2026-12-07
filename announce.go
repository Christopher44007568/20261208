package a11ysummary

import (
	"fmt"
	"sync"
	"time"
)

// Announcement is one entry spoken through the live region.
type Announcement struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	NodeID string    `json:"nodeId,omitempty"`
	Text   string    `json:"text"`
}

// Announcer drives the polite live region of the large checkbox list.
//
// Rules implemented here:
//   - virtual scrolling recycles DOM nodes; a node that was already announced
//     is never re-announced when it is rendered again;
//   - batch selection changes coalesce into a single final announcement;
//   - fast scrolling only announces the final resting group and its counts;
//   - clearing the selection keeps the focus record intact.
type Announcer struct {
	mu             sync.Mutex
	state          SelectionState
	summary        *Summary
	announcedNodes map[string]bool
	log            []Announcement
	scrollQuiet    time.Duration
	pendingGroup   string
	hasPending     bool
	timer          *time.Timer
}

// NewAnnouncer creates an announcer bound to an initial selection state.
// scrollQuiet is the debounce window for fast scrolling.
func NewAnnouncer(state SelectionState, scrollQuiet time.Duration) *Announcer {
	return &Announcer{
		state:          state,
		announcedNodes: make(map[string]bool),
		scrollQuiet:    scrollQuiet,
	}
}

// State returns the current selection state.
func (a *Announcer) State() SelectionState {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state
}

// Log returns all announcements emitted so far.
func (a *Announcer) Log() []Announcement {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Announcement, len(a.log))
	copy(out, a.log)
	return out
}

func (a *Announcer) push(kind, nodeID, text string) {
	a.log = append(a.log, Announcement{At: time.Now(), Kind: kind, NodeID: nodeID, Text: text})
}

// RenderNode is called by the virtual scroller whenever a row node enters
// the viewport. Recycled nodes (already announced) are skipped so screen
// readers never hear the same row twice.
func (a *Announcer) RenderNode(nodeID, label string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.announcedNodes[nodeID] {
		return false
	}
	a.announcedNodes[nodeID] = true
	a.push("node", nodeID, label)
	return true
}

// RecycleNode is called when the virtual scroller tears a row down. The
// announcement history is intentionally kept: re-rendering the node later
// must stay silent.
func (a *Announcer) RecycleNode(nodeID string) {}

// ApplySummary installs a freshly merged summary (from the simulator flow)
// and announces it once per signature.
func (a *Announcer) ApplySummary(s *Summary) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.summary != nil && a.summary.Signature == s.Signature {
		return
	}
	a.summary = s
	a.push("summary", "", s.Announcement)
}

// BatchOp is one selection mutation inside a batch.
type BatchOp struct {
	Select   bool
	ItemID   string
	Excluded bool
}

// ApplyBatch applies many selection ops but only announces the final merged
// result, never the intermediate states.
func (a *Announcer) ApplyBatch(payload *Payload, ops []BatchOp) *Summary {
	a.mu.Lock()
	selected := make(map[string]bool, len(a.state.SelectedIDs))
	for _, id := range a.state.SelectedIDs {
		selected[id] = true
	}
	excluded := make(map[string]bool, len(a.state.ExcludedIDs))
	for _, id := range a.state.ExcludedIDs {
		excluded[id] = true
	}
	for _, op := range ops {
		if op.Excluded {
			excluded[op.ItemID] = true
			continue
		}
		if op.Select {
			selected[op.ItemID] = true
		} else {
			delete(selected, op.ItemID)
		}
	}
	a.state.SelectedIDs = a.state.SelectedIDs[:0]
	for id := range selected {
		a.state.SelectedIDs = append(a.state.SelectedIDs, id)
	}
	a.state.ExcludedIDs = a.state.ExcludedIDs[:0]
	for id := range excluded {
		a.state.ExcludedIDs = append(a.state.ExcludedIDs, id)
	}
	s := MergeSummary(payload, a.state)
	if a.summary == nil || a.summary.Signature != s.Signature {
		a.summary = s
		a.push("batch", "", s.Announcement)
	}
	a.mu.Unlock()
	return s
}

// ScrollTo records the group under the viewport. Rapid successive calls are
// debounced: only the final resting group is announced, with its counts.
func (a *Announcer) ScrollTo(payload *Payload, groupID string) {
	a.mu.Lock()
	a.state.CurrentGroupID = groupID
	a.pendingGroup = groupID
	a.hasPending = true
	if a.timer != nil {
		a.timer.Stop()
	}
	a.timer = time.AfterFunc(a.scrollQuiet, func() { a.flushScroll(payload) })
	a.mu.Unlock()
}

// FlushScroll forces the pending scroll announcement out (used by tests and
// by the list when scrolling settles).
func (a *Announcer) FlushScroll(payload *Payload) {
	a.mu.Lock()
	if a.timer != nil {
		a.timer.Stop()
	}
	a.mu.Unlock()
	a.flushScroll(payload)
}

func (a *Announcer) flushScroll(payload *Payload) {
	a.mu.Lock()
	if !a.hasPending {
		a.mu.Unlock()
		return
	}
	a.hasPending = false
	s := MergeSummary(payload, a.state)
	a.summary = s
	cg := s.CurrentGroup
	text := fmt.Sprintf("当前分组：%s，本组已选 %d 项；跨 %d 个分组共已选 %d 项。",
		cg.Label, cg.Selected, len(s.CrossFilterGroups), s.SelectedTotal)
	if cg.PendingDependencies {
		text = fmt.Sprintf("当前分组 %s 的档案记录等待补齐；跨 %d 个分组共已选 %d 项。",
			cg.GroupID, len(s.CrossFilterGroups), s.SelectedTotal)
	}
	a.push("scroll", "", text)
	a.mu.Unlock()
}

// ClearSelection empties the selection and exclusion sets but preserves the
// focus record so keyboard users keep their place in the list.
func (a *Announcer) ClearSelection(payload *Payload) *Summary {
	a.mu.Lock()
	a.state.SelectedIDs = nil
	a.state.ExcludedIDs = nil
	// FocusItemID deliberately untouched.
	s := MergeSummary(payload, a.state)
	a.summary = s
	a.push("clear", "", s.Announcement)
	a.mu.Unlock()
	return s
}
