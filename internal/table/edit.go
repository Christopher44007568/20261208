package table

import "fmt"

// SetSelection replaces the selection state explicitly. Collapsing a parent or
// filtering rows is a view-only operation on the frontend and never calls here,
// which is how selections survive collapsing: the model simply does not touch
// them.
func (s *Store) SetSelection(ids []string, selected bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelled {
		return ErrTaskCancelled
	}
	snap := s.takeSnapshot()
	for _, id := range ids {
		r, ok := s.records[id]
		if !ok {
			s.restoreSnapshot(snap)
			return fmt.Errorf("%w: %s", ErrNotFound, id)
		}
		r.Selected = selected
	}
	s.undo = append(s.undo, snap)
	s.version++
	return nil
}

// BatchItem is one row of a batch edit.
type BatchItem struct {
	RecordID string         `json:"recordId"`
	Values   map[string]any `json:"values"`
	Refs     []string       `json:"refs,omitempty"`
}

// BatchResult reports per-item failures. Only failed IDs remain selected in
// the table; successful IDs are unselected.
type BatchResult struct {
	Version int         `json:"version"`
	Failed  []BatchFail `json:"failed"`
	Applied []string    `json:"applied"`
	UndoID  int         `json:"undoId"`
}

type BatchFail struct {
	RecordID string `json:"recordId"`
	Reason   string `json:"reason"`
}

// BatchEdit validates every item against the snapshot first. If any item is
// invalid, nothing is applied (no partial structure change) and the invalid
// IDs become the remaining selection. If all items validate, they apply in one
// transaction, aggregates for the affected subtrees recompute, and one undo
// entry restores the complete prior state including hierarchy.
func (s *Store) BatchEdit(items []BatchItem) (*BatchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cancelled {
		return nil, ErrTaskCancelled
	}
	if len(items) == 0 {
		return nil, ErrEmptyUpdate
	}

	snap := s.takeSnapshot()

	// Validation phase: pure reads, no mutation.
	fails := []BatchFail{}
	failSet := map[string]bool{}
	applySet := map[string]bool{}
	for _, it := range items {
		if _, ok := s.records[it.RecordID]; !ok {
			fails = append(fails, BatchFail{it.RecordID, "record not found"})
			failSet[it.RecordID] = true
			continue
		}
		for _, ref := range it.Refs {
			if _, ok := s.records[ref]; !ok {
				fails = append(fails, BatchFail{it.RecordID, "dangling reference: " + ref})
				failSet[it.RecordID] = true
				break
			}
		}
		if failSet[it.RecordID] {
			continue
		}
		for k := range it.Values {
			if !columnExists(s.columns, k) {
				fails = append(fails, BatchFail{it.RecordID, "unknown column: " + k})
				failSet[it.RecordID] = true
				break
			}
		}
		if !failSet[it.RecordID] {
			applySet[it.RecordID] = true
		}
	}

	if len(fails) > 0 {
		// No data changes at all. Adjust selection so only the failed items
		// stay selected; everything else clears.
		for id, r := range s.records {
			r.Selected = failSet[id]
		}
		s.undo = append(s.undo, snap)
		s.version++
		return &BatchResult{
			Version: s.version, Failed: fails, Applied: []string{},
			UndoID: len(s.undo),
		}, nil
	}

	// Apply phase: every validated item mutates against the same locked state.
	affected := map[string]bool{}
	for _, it := range items {
		r := s.records[it.RecordID]
		for k, v := range it.Values {
			if r.Values == nil {
				r.Values = map[string]any{}
			}
			r.Values[k] = v
		}
		if it.Refs != nil {
			r.Refs = append([]string(nil), it.Refs...)
		}
		r.Selected = false // success clears selection
		affected[it.RecordID] = true
		for _, a := range ancestors(s.records, it.RecordID) {
			affected[a] = true
		}
	}
	recomputeAffected(s.records, s.columns, s.aggs, affected)

	s.undo = append(s.undo, snap)
	s.version++
	applied := mapsKeys(applySet)
	return &BatchResult{
		Version: s.version, Applied: applied, Failed: []BatchFail{},
		UndoID: len(s.undo),
	}, nil
}

func columnExists(cols []*Column, key string) bool {
	for _, c := range cols {
		if c.Key == key {
			return true
		}
	}
	return false
}
