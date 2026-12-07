package table

// MoveRequest moves RecordID under NewParentID (empty string => root level).
type MoveRequest struct {
	RecordID    string `json:"recordId"`
	NewParentID string `json:"newParentId"`
}

// MoveResult reports the new version, the recomputed paths and the set of
// nodes whose aggregates were recomputed.
type MoveResult struct {
	Version  int      `json:"version"`
	OldPath  string   `json:"oldPath"`
	NewPath  string   `json:"newPath"`
	Affected []string `json:"affected"`
}

// Move performs a transactional cross-level move. All validation runs against
// the pre-mutation state; the mutation itself cannot fail midway, and a failed
// post-check restores the snapshot, so a half-moved structure is never visible.
func (s *Store) Move(req MoveRequest) (*MoveResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cancelled {
		return nil, ErrTaskCancelled
	}
	r, ok := s.records[req.RecordID]
	if !ok {
		return nil, ErrNotFound
	}
	if req.NewParentID != "" {
		if _, ok := s.records[req.NewParentID]; !ok {
			return nil, ErrBadParent
		}
		// A node cannot move into itself or one of its descendants.
		if isDescendant(s.records, req.RecordID, req.NewParentID) {
			return nil, ErrCycle
		}
	}

	snap := s.takeSnapshot()
	oldPath := pathOf(s.records, req.RecordID)
	oldAncestors := ancestors(s.records, req.RecordID)

	r.ParentID = req.NewParentID
	r.ChildOrder = s.nextChildOrder(req.NewParentID)

	// Post-mutation integrity gate. References are ID-based and stay resolvable
	// across moves; if anything breaks, roll the whole move back.
	if err := checkReferences(s.records); err != nil {
		s.restoreSnapshot(snap)
		return nil, err
	}

	affected := map[string]bool{req.RecordID: true}
	for _, id := range oldAncestors {
		affected[id] = true
	}
	for _, id := range ancestors(s.records, req.RecordID) {
		affected[id] = true
	}
	for id := range descendantSet(s.records, req.RecordID) {
		affected[id] = true
	}
	recomputeAffected(s.records, s.columns, s.aggs, affected)

	s.undo = append(s.undo, snap)
	s.version++

	ids := mapsKeys(affected)
	return &MoveResult{
		Version: s.version, OldPath: oldPath,
		NewPath: pathOf(s.records, req.RecordID), Affected: ids,
	}, nil
}

func (s *Store) takeSnapshot() Snapshot {
	recs := make(map[string]*Record, len(s.records))
	for id, r := range s.records {
		recs[id] = cloneRecord(r)
	}
	return Snapshot{Records: recs, Version: s.version}
}

func (s *Store) nextChildOrder(parentID string) int {
	maxOrder := -1
	for _, r := range s.records {
		if r.ParentID == parentID && r.ChildOrder > maxOrder {
			maxOrder = r.ChildOrder
		}
	}
	return maxOrder + 1
}

func checkReferences(recs map[string]*Record) error {
	for _, r := range recs {
		for _, ref := range r.Refs {
			if _, ok := recs[ref]; !ok {
				return ErrRefBroken
			}
		}
	}
	return nil
}

// pathOf returns a slash-joined ID path from the root to the record. Moving a
// node changes its path and every descendant's path; the view recomputes these
// after each move so references display current locations.
func pathOf(recs map[string]*Record, id string) string {
	var chain []string
	cur := id
	for cur != "" {
		chain = append([]string{cur}, chain...)
		r, ok := recs[cur]
		if !ok {
			break
		}
		cur = r.ParentID
	}
	out := ""
	for i, c := range chain {
		if i > 0 {
			out += "/"
		}
		out += c
	}
	return out
}
