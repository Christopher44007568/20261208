package review

import "fmt"

// Impact describes one derived field affected by a pending choice.
type Impact struct {
	PK    string
	Field string
	// Before is the value the merged record would have without this choice,
	// After is the value with the choice applied.
	Before Value
	After  Value
	// ConfirmedDecision is true when the affected field already carries a
	// confirmed decision; the merge keeps that confirmed value regardless.
	ConfirmedDecision bool
}

// PreviewImpact lists every derived field affected if the user picks
// `source` for (pk, field). It performs no mutation, so it can be called
// freely before the user chooses a side.
func (s *Store) PreviewImpact(pk, field, source string) ([]Impact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sources[source]; !ok {
		return nil, fmt.Errorf("review: unknown source %q", source)
	}
	affected := s.deps.Affected(field)
	impacts := make([]Impact, 0, len(affected))
	for _, derived := range affected {
		imp := Impact{PK: pk, Field: derived}
		imp.Before = s.resolvedValueLocked(pk, derived, field, "")
		imp.After = s.resolvedValueLocked(pk, derived, field, source)
		if dec, ok := s.decisions[decisionKey(pk, derived)]; ok && dec.State == DecisionConfirmed {
			imp.ConfirmedDecision = true
			imp.After = dec.Value // confirmed decisions are never recomputed away
		}
		impacts = append(impacts, imp)
	}
	return impacts, nil
}

// resolvedValueLocked computes what value `target` would take in the merged
// record, optionally pretending (pk, pendingField) is resolved from
// `pendingSource`. Derivation here is value propagation: a derived field
// inherits the resolved value of its upstream field when it has no decision
// and no direct value of its own.
func (s *Store) resolvedValueLocked(pk, target, pendingField, pendingSource string) Value {
	if dec, ok := s.decisions[decisionKey(pk, target)]; ok && dec.State == DecisionConfirmed {
		return dec.Value
	}
	if target == pendingField && pendingSource != "" {
		if rec, ok := s.sources[pendingSource].Records[pk]; ok {
			return rec.Fields[target]
		}
	}
	// Walk upstream: use the resolved value of the first field that feeds
	// this one, else fall back to the newest source's own value.
	for up, downs := range s.deps.derived {
		for _, d := range downs {
			if d == target {
				return s.resolvedValueLocked(pk, up, pendingField, pendingSource)
			}
		}
	}
	for _, name := range sortedKeys(s.sources) {
		if rec, ok := s.sources[name].Records[pk]; ok {
			if v, ok := rec.Fields[target]; ok {
				return v
			}
		}
	}
	return ""
}

// Decide records a per-field choice as a pending operation and returns its
// idempotency key (opID). The decision only becomes visible as confirmed
// when a success receipt arrives for that opID; a retried Decide with the
// same (pk, field) while pending returns the existing op instead of
// duplicating it.
//
// baseRevision must match the current store revision, so two concurrent
// edits cannot both succeed — the loser gets ErrStaleRevision and must
// reload instead of silently winning.
func (s *Store) Decide(pk, field, source string, baseRevision uint64) (*Decision, []Impact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.sources[source]
	if !ok {
		return nil, nil, fmt.Errorf("review: unknown source %q", source)
	}
	rec, ok := src.Records[pk]
	if !ok {
		return nil, nil, fmt.Errorf("review: source %q has no record %q", source, pk)
	}
	value, ok := rec.Fields[field]
	if !ok {
		return nil, nil, fmt.Errorf("review: source %q record %q has no field %q", source, pk, field)
	}

	// Idempotent retry first: the same pending choice re-returns its op
	// without mutating, regardless of the revision the client still holds.
	key := decisionKey(pk, field)
	if existing, ok := s.decisions[key]; ok && existing.State == DecisionPending && existing.Source == source {
		copied := *existing // idempotent retry of the same pending choice
		return &copied, nil, nil
	}
	if baseRevision != s.revision {
		return nil, nil, ErrStaleRevision
	}

	s.revision++
	dec := &Decision{
		PK: pk, Field: field, Source: source, Value: value,
		State: DecisionPending, Revision: s.revision,
		OpID: fmt.Sprintf("op-%d", s.revision),
	}
	s.decisions[key] = dec

	impacts := make([]Impact, 0)
	for _, derived := range s.deps.Affected(field) {
		imp := Impact{PK: pk, Field: derived}
		if other, ok := s.decisions[decisionKey(pk, derived)]; ok && other.State == DecisionConfirmed {
			imp.ConfirmedDecision = true
			imp.After = other.Value
		} else {
			imp.After = s.resolvedValueLocked(pk, derived, "", "")
		}
		impacts = append(impacts, imp)
	}
	copied := *dec
	return &copied, impacts, nil
}

// UndoDecision revokes exactly one decision. Other confirmed decisions keep
// their resolved value snapshots, so a partial undo can never corrupt fields
// the user already confirmed.
func (s *Store) UndoDecision(pk, field string, baseRevision uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if baseRevision != s.revision {
		return ErrStaleRevision
	}
	key := decisionKey(pk, field)
	dec, ok := s.decisions[key]
	if !ok || dec.State == DecisionRevoked {
		return fmt.Errorf("review: no active decision for %q/%q", pk, field)
	}
	s.revision++
	dec.State = DecisionRevoked
	dec.Revision = s.revision
	return nil
}

// Decisions returns a snapshot of all decisions, confirmed first.
func (s *Store) Decisions() []Decision {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Decision, 0, len(s.decisions))
	for _, key := range sortedKeys(s.decisions) {
		out = append(out, *s.decisions[key])
	}
	return out
}
