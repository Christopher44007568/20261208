package store

import "time"

// RecordFilter selects records for a read-only query.
type RecordFilter struct {
	RequestID  string
	TemplateID string
	Limit      int
}

// ListRecords returns immutable records, newest first. Records are never
// modified or deleted here, so historical entries stay read-only and listing
// never interrupts ongoing operations.
func (s *Store) ListRecords(f RecordFilter) []*Record {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []*Record
	for i := len(s.records) - 1; i >= 0; i-- {
		r := s.records[i]
		if f.RequestID != "" && r.RequestID != f.RequestID {
			continue
		}
		if f.TemplateID != "" && r.TemplateID != f.TemplateID {
			continue
		}
		cp := *r
		out = append(out, &cp)
		if f.Limit > 0 && len(out) >= f.Limit {
			break
		}
	}
	return out
}

// GetRecord returns one read-only record.
func (s *Store) GetRecord(id string) (*Record, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.records {
		if r.ID == id {
			cp := *r
			return &cp, true
		}
	}
	return nil, false
}

// BeginRequest registers a request identity. The first call stores the
// original payload; subsequent calls with the same requestId are treated as
// retries and reuse the stored payload, preserving the original identity.
// It returns the effective payload, the 1-based attempt number, and whether
// this is a retry.
func (s *Store) BeginRequest(requestID, operation, templateID string, payload []byte, failOnce bool) ([]byte, int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if snap, ok := s.requests[requestID]; ok {
		snap.attempts++
		return snap.payload, snap.attempts, false
	}
	snap := &requestSnapshot{
		operation:  operation,
		templateID: templateID,
		payload:    append([]byte(nil), payload...),
		failOnce:   failOnce,
		attempts:   1,
	}
	s.requests[requestID] = snap
	return snap.payload, 1, snap.failOnce
}

// AppendRecord adds an immutable record and links it to the request identity.
func (s *Store) AppendRecord(requestID, operation, templateID, status, errMsg string,
	line, col int, expr, snapshot string) *Record {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := &Record{
		ID:           newID("rec"),
		RequestID:    requestID,
		Operation:    operation,
		TemplateID:   templateID,
		Status:       status,
		ErrorMessage: errMsg,
		Line:         line,
		Col:          col,
		Expr:         expr,
		Snapshot:     snapshot,
		CreatedAt:    time.Now().UTC(),
	}
	s.records = append(s.records, rec)
	if snap, ok := s.requests[requestID]; ok {
		snap.recordIDs = append(snap.recordIDs, rec.ID)
		rec.Attempt = snap.attempts
	}
	cp := *rec
	return &cp
}

// RequestAttempts reports how many attempts a request identity has made.
func (s *Store) RequestAttempts(requestID string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if snap, ok := s.requests[requestID]; ok {
		return snap.attempts
	}
	return 0
}
