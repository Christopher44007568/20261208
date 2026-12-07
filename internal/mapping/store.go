package mapping

import (
	"fmt"
	"sync"
)

// Store is the in-memory application state. All methods are goroutine-safe so
// different entry points can open the conflict workbench in parallel: history
// stays readable while another entry point mutates mappings.
type Store struct {
	mu       sync.RWMutex
	tree     []HeaderNode
	targets  []TargetField
	bindings []Binding

	snapshots []Snapshot
	history   []HistoryEntry
	requests  []RequestRecord

	histSeq int
	snapSeq int
	reqSeq  int
}

// NewStore builds a store seeded with the demo header tree, targets and
// confirmed bindings.
func NewStore() *Store {
	return &Store{
		tree:     SeedTree(),
		targets:  SeedTargets(),
		bindings: SeedBindings(),
	}
}

// StateView is the full payload returned to a freshly opened workbench.
type StateView struct {
	Tree     []HeaderNode   `json:"tree"`
	Targets  []TargetField  `json:"targets"`
	Bindings []Binding      `json:"bindings"`
	Leaves   []HeaderNode   `json:"leaves"`
	Report   Report         `json:"report"`
	History  []HistoryEntry `json:"history"`
}

// State returns a deep, detached view of current state plus a live report.
func (s *Store) State() StateView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tree := CloneTree(s.tree)
	report := Detect(tree, s.targets, s.bindings)
	return StateView{
		Tree:     tree,
		Targets:  append([]TargetField(nil), s.targets...),
		Bindings: CloneBindings(s.bindings),
		Leaves:   Leaves(tree),
		Report:   report,
		History:  s.historyCopyLocked(),
	}
}

// ValidateBindings rejects references to unknown leaves/targets and duplicate
// rows for the same leaf. An empty targetID means intentionally unmapped.
func (s *Store) ValidateBindings(bindings []Binding) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	leafSet := map[string]bool{}
	targetSet := map[string]bool{}
	for _, leaf := range Leaves(s.tree) {
		leafSet[leaf.ID] = true
	}
	for _, t := range s.targets {
		targetSet[t.ID] = true
	}
	seenLeaf := map[string]bool{}
	for _, b := range bindings {
		if !leafSet[b.LeafID] {
			return fmt.Errorf("未知表头字段身份 %q", b.LeafID)
		}
		if seenLeaf[b.LeafID] {
			return fmt.Errorf("字段 %q 出现重复绑定行", b.LeafID)
		}
		seenLeaf[b.LeafID] = true
		if b.TargetID != "" && !targetSet[b.TargetID] {
			return fmt.Errorf("未知目标字段 %q", b.TargetID)
		}
	}
	return nil
}

// Preview validates candidate bindings and returns the conflict report without
// changing confirmed state. The UI calls this before batch apply to list
// affected fields.
func (s *Store) Preview(bindings []Binding) (Report, error) {
	if err := s.ValidateBindings(bindings); err != nil {
		return Report{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Detect(s.tree, s.targets, bindings), nil
}

// Reorder moves header groups/leaves to the given display order. Bindings are
// keyed by leaf identity, so confirmed mappings are not rebound.
func (s *Store) Reorder(orderedLeafIDs []string) (StateView, error) {
	s.mu.Lock()
	tree, err := ReorderLeaves(s.tree, orderedLeafIDs)
	s.mu.Unlock()
	if err != nil {
		return StateView{}, err
	}
	s.mu.Lock()
	s.tree = tree
	s.mu.Unlock()
	return s.State(), nil
}
