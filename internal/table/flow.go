package table

import "fmt"

// Undo pops the most recent mutation and restores that snapshot, which also
// restores the original parent/child hierarchy after a move or failed batch.
func (s *Store) Undo() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.undo) == 0 {
		return s.version, fmt.Errorf("nothing to undo")
	}
	snap := s.undo[len(s.undo)-1]
	s.undo = s.undo[:len(s.undo)-1]
	s.restoreSnapshot(snap)
	return s.version, nil
}

func (s *Store) UndoDepth() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.undo)
}

// Skip marks a record as skipped in the flow and requires a reason, so the
// audit trail always explains why an object was skipped.
func (s *Store) Skip(recordID, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelled {
		return ErrTaskCancelled
	}
	if reason == "" {
		return ErrSkipNoReason
	}
	r, ok := s.records[recordID]
	if !ok {
		return ErrNotFound
	}
	snap := s.takeSnapshot()
	r.SkipReason = reason
	r.Selected = false
	s.undo = append(s.undo, snap)
	s.version++
	return nil
}

// Cancel marks the current flow cancelled. Subsequent mutating calls fail with
// ErrTaskCancelled until the flow is reset; existing data is left intact.
func (s *Store) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelled = true
}

func (s *Store) Cancelled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancelled
}

// Resume clears the cancellation flag after the user starts a fresh flow.
func (s *Store) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelled = false
}

// RowView is one serialized row with its current location path.
type RowView struct {
	*Record
	Depth int    `json:"depth"`
	Path  string `json:"path"`
}

// View returns rows, columns, aggregates and version in one locked read.
func (s *Store) View() *Table {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs := make([]*Record, 0, len(s.records))
	for _, r := range s.records {
		recs = append(recs, cloneRecord(r))
	}
	sortByTree(recs, s.records)
	paths := make(map[string]string, len(s.records))
	for id := range s.records {
		paths[id] = pathOf(s.records, id)
	}
	return &Table{
		Records:    recs,
		Columns:    cloneColumns(s.columns),
		Aggregates: s.aggs.list(),
		Paths:      paths,
		Version:    s.version,
	}
}

// sortByTree orders records as a depth-first preorder walk using ChildOrder,
// which is the stable display order for the tree table.
func sortByTree(out []*Record, live map[string]*Record) {
	kids := map[string][]*Record{}
	for _, r := range out {
		kids[r.ParentID] = append(kids[r.ParentID], r)
	}
	for pid := range kids {
		sortRecords(kids[pid])
	}
	idx := 0
	var walk func(parent string)
	walk = func(parent string) {
		for _, r := range kids[parent] {
			out[idx] = r
			idx++
			walk(r.ID)
		}
	}
	walk("")
}
