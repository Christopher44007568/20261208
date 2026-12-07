package mapping

import "time"

const maxSnapshots = 10

// Apply validates and commits a candidate binding set. A snapshot of the
// previous tree and bindings is pushed for undo, and a read-only history
// entry is recorded with the request source.
func (s *Store) Apply(bindings []Binding, source, entryID string) (Report, StateView, error) {
	if err := s.ValidateBindings(bindings); err != nil {
		return Report{}, StateView{}, err
	}
	s.mu.Lock()
	report := Detect(s.tree, s.targets, bindings)
	if !report.CanApply {
		s.mu.Unlock()
		return report, StateView{}, ErrConflicts
	}

	s.pushSnapshotLocked("apply:" + source)
	s.bindings = CloneBindings(bindings)

	s.histSeq++
	keys := make([]string, 0, len(bindings))
	for _, b := range bindings {
		if b.TargetID != "" {
			keys = append(keys, b.LeafID+"->"+b.TargetID)
		}
	}
	s.history = append(s.history, HistoryEntry{
		ID:          s.histSeq,
		Source:      source,
		EntryID:     entryID,
		AppliedAt:   nowTS(),
		BindingKeys: keys,
		ConflictCnt: len(report.Conflicts),
		Undoable:    true,
	})
	s.mu.Unlock()

	return report, s.State(), nil
}

// Undo restores the most recent snapshot (original header tree and bindings).
// The corresponding history entry is marked non-undoable but remains visible
// and read-only.
func (s *Store) Undo() (StateView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.snapshots) == 0 {
		return StateView{}, ErrNothingToUndo
	}
	snap := s.snapshots[len(s.snapshots)-1]
	s.snapshots = s.snapshots[:len(s.snapshots)-1]
	s.tree = CloneTree(snap.Tree)
	s.bindings = CloneBindings(snap.Bindings)
	if len(s.history) > 0 {
		s.history[len(s.history)-1].Undoable = false
	}
	tree := CloneTree(s.tree)
	report := Detect(tree, s.targets, s.bindings)
	return StateView{
		Tree:     tree,
		Targets:  append([]TargetField(nil), s.targets...),
		Bindings: CloneBindings(s.bindings),
		Leaves:   Leaves(tree),
		Report:   report,
		History:  s.historyCopyLocked(),
	}, nil
}

// History returns a copy of the read-only history for parallel entry points.
func (s *Store) History() []HistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.historyCopyLocked()
}

func (s *Store) historyCopyLocked() []HistoryEntry {
	out := make([]HistoryEntry, len(s.history))
	copy(out, s.history)
	return out
}

func (s *Store) pushSnapshotLocked(reason string) {
	s.snapSeq++
	snap := Snapshot{
		ID:       s.snapSeq,
		Reason:   reason,
		Tree:     CloneTree(s.tree),
		Bindings: CloneBindings(s.bindings),
	}
	s.snapshots = append(s.snapshots, snap)
	if len(s.snapshots) > maxSnapshots {
		s.snapshots = s.snapshots[len(s.snapshots)-maxSnapshots:]
	}
}

// RecordRequest appends one stub request record. Abnormal requests carry the
// failure reason in record.Reason.
func (s *Store) RecordRequest(method, path, source, entryID string, status int, reason string) RequestRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqSeq++
	rec := RequestRecord{
		Seq:      s.reqSeq,
		At:       nowTS(),
		Method:   method,
		Path:     path,
		Source:   source,
		EntryID:  entryID,
		Reason:   reason,
		Status:   status,
		HasError: status >= 400,
	}
	s.requests = append(s.requests, rec)
	return rec
}

// Requests returns a copy of all recorded stub requests.
func (s *Store) Requests() []RequestRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]RequestRecord, len(s.requests))
	copy(out, s.requests)
	return out
}

func nowTS() string {
	return time.Now().Format(time.RFC3339)
}
