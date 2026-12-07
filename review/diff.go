package review

// Diff aligns every source by primary key and computes the per-field
// difference across all sources. The result is deterministic: primary keys
// and fields are sorted.
func (s *Store) Diff() []FieldDiff {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.diffLocked()
}

func (s *Store) diffLocked() []FieldDiff {
	sourceNames := sortedKeys(s.sources)

	// Align records by primary key across all sources.
	pkSet := map[string]bool{}
	for _, src := range s.sources {
		for pk := range src.Records {
			pkSet[pk] = true
		}
	}

	var diffs []FieldDiff
	for _, pk := range sortedKeys(pkSet) {
		fieldSet := map[string]bool{}
		for _, name := range sourceNames {
			if rec, ok := s.sources[name].Records[pk]; ok {
				for f := range rec.Fields {
					fieldSet[f] = true
				}
			}
		}
		for _, field := range sortedKeys(fieldSet) {
			diffs = append(diffs, s.fieldDiffLocked(sourceNames, pk, field))
		}
	}
	return diffs
}

// fieldDiffLocked classifies one (pk, field) pair across sources.
//
// A pair becomes a conflict when at least one source adds the field (present
// with a value) while another source deleted it (absent) — add and delete
// occurring at the same time can never auto-resolve.
func (s *Store) fieldDiffLocked(sourceNames []string, pk, field string) FieldDiff {
	d := FieldDiff{
		PK:      pk,
		Field:   field,
		Values:  map[string]Value{},
		Present: map[string]bool{},
	}
	presentCount := 0
	for _, name := range sourceNames {
		rec, ok := s.sources[name].Records[pk]
		if !ok {
			continue // whole record absent in this source
		}
		if v, ok := rec.Fields[field]; ok {
			d.Values[name] = v
			d.Present[name] = true
			presentCount++
		}
	}

	switch {
	case presentCount == len(sourceNames):
		d.Status = StatusIdentical
		for _, v := range d.Values {
			if v != d.Values[sourceNames[0]] {
				d.Status = StatusDifferent
				break
			}
		}
	case presentCount == 0:
		d.Status = StatusDeleted // deleted everywhere it could exist
	default:
		// Present in some sources, absent in others: an add and a delete
		// against the same key meet -> conflict.
		d.Status = StatusConflict
	}
	return d
}

// OpenDiffs returns only the diffs that still need a decision (anything not
// identical and not yet confirmed).
func (s *Store) OpenDiffs() []FieldDiff {
	s.mu.Lock()
	defer s.mu.Unlock()
	var open []FieldDiff
	for _, d := range s.diffLocked() {
		if d.Status == StatusIdentical {
			continue
		}
		if dec, ok := s.decisions[decisionKey(d.PK, d.Field)]; ok && dec.State == DecisionConfirmed {
			continue
		}
		open = append(open, d)
	}
	return open
}
