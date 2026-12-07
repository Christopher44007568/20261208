package review

import "fmt"

// Sink is the write-back target for a merge. Apply must persist the full
// batch or return an error persisting none of it.
type Sink interface {
	Apply(records []Record) error
}

// Merge resolves every diff into a final record set and writes it back
// atomically. If any conflict or non-identical diff lacks a confirmed
// decision, or if the sink fails, nothing is written back — a failed merge
// never leaves a half-written result behind.
func (s *Store) Merge(sink Sink) ([]Record, error) {
	s.mu.Lock()

	diffs := s.diffLocked()
	for _, d := range diffs {
		if d.Status == StatusIdentical {
			continue
		}
		dec, ok := s.decisions[decisionKey(d.PK, d.Field)]
		if !ok || dec.State != DecisionConfirmed {
			s.mu.Unlock()
			return nil, fmt.Errorf("%w: %s/%s (%s)", ErrConflictUnresolved, d.PK, d.Field, d.Status)
		}
	}

	// Stage the full result set before touching any target.
	pkSet := map[string]bool{}
	for _, src := range s.sources {
		for pk := range src.Records {
			pkSet[pk] = true
		}
	}
	staged := make([]Record, 0, len(pkSet))
	for _, pk := range sortedKeys(pkSet) {
		rec := Record{PK: pk, Fields: map[string]Value{}}
		for _, d := range diffs {
			if d.PK != pk {
				continue
			}
			rec.Fields[d.Field] = s.resolvedValueLocked(pk, d.Field, "", "")
		}
		staged = append(staged, rec)
	}
	s.mu.Unlock()

	// Write-back happens outside the lock but is all-or-nothing: the sink
	// either accepts the whole staged batch or the merge reports failure and
	// the store keeps its previous merged state untouched.
	if sink != nil {
		if err := sink.Apply(staged); err != nil {
			return nil, fmt.Errorf("review: merge write-back failed: %w", err)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.merged = make(map[string]Record, len(staged))
	for _, rec := range staged {
		s.merged[rec.PK] = cloneRecord(rec)
	}
	s.mergeLog = append(s.mergeLog, fmt.Sprintf("merged %d records at revision %d", len(staged), s.revision))
	s.revision++
	return staged, nil
}

// Merged returns the last successfully merged record set.
func (s *Store) Merged() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Record, 0, len(s.merged))
	for _, pk := range sortedKeys(s.merged) {
		out = append(out, cloneRecord(s.merged[pk]))
	}
	return out
}
