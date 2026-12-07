package review

import "fmt"

// RestoreSession starts a fresh review session (e.g. the UI was restored
// from an old version) and returns its epoch. Every callback from an older
// session carries a smaller epoch and is rejected, so stale callbacks can
// never touch the current review content.
func (s *Store) RestoreSession() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.revision++
	// Pending operations belong to the old session: without its receipts
	// they can never confirm, so drop them rather than leave ghosts.
	for key, dec := range s.decisions {
		if dec.State == DecisionPending {
			delete(s.decisions, key)
		}
	}
	return s.epoch
}

// ApplyReceipt processes an asynchronous acknowledgement for a pending
// operation.
//
//   - Receipts from an old session epoch are rejected (ErrStaleEpoch).
//   - Receipts are idempotent: a retried receipt for an already processed
//     opID returns the recorded outcome without re-applying anything.
//   - A failure receipt marks the decision failed — it never confirms it —
//     so the reviewer cannot display success when the backend reported
//     failure, even if a concurrent edit raced the receipt.
func (s *Store) ApplyReceipt(r Receipt) (*Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Epoch != s.epoch {
		return nil, ErrStaleEpoch
	}
	if _, done := s.receipts[r.OpID]; done {
		for _, dec := range s.decisions {
			if dec.OpID == r.OpID {
				copied := *dec
				return &copied, nil // idempotent retry
			}
		}
		return nil, nil // op already gone (e.g. session restored)
	}

	var target *Decision
	for _, dec := range s.decisions {
		if dec.OpID == r.OpID {
			target = dec
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("review: unknown operation %q", r.OpID)
	}
	if target.State != DecisionPending {
		return nil, fmt.Errorf("review: operation %q already settled", r.OpID)
	}

	s.receipts[r.OpID] = true
	s.revision++
	if r.Success {
		target.State = DecisionConfirmed
	} else {
		target.State = DecisionFailed
	}
	target.Revision = s.revision
	copied := *target
	return &copied, nil
}
