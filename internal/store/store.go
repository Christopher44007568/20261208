package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
)

// ErrNotFound is returned when a record id is unknown.
var ErrNotFound = errors.New("fpdebug: record not found")

// Record keeps the exact bytes served to one concurrent request so a later
// replay is byte-for-byte identical even while other requests keep arriving.
type Record struct {
	ID        string
	RequestID string
	BatchID   string
	Label     string
	Body      []byte
}

// Store is safe for concurrent use. Every request gets its own record;
// no response ever overwrites or mutates another.
type Store struct {
	mu      sync.RWMutex
	counter int64
	byID    map[string]*Record
	byReq   map[string]string
	order   []string
}

func New() *Store {
	return &Store{byID: map[string]*Record{}, byReq: map[string]string{}}
}

// Save stores an independent response and returns its record id.
func (s *Store) Save(requestID, batchID, label string, body []byte) string {
	sum := sha256.Sum256(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counter++
	id := "rec-" + pad6(s.counter) + "-" + hex.EncodeToString(sum[:])[:8]
	rec := &Record{ID: id, RequestID: requestID, BatchID: batchID, Label: label, Body: append([]byte(nil), body...)}
	s.byID[id] = rec
	s.byReq[requestID] = id
	s.order = append(s.order, id)
	return id
}

// Get returns an immutable copy of one record.
func (s *Store) Get(id string) (*Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.byID[id]
	if !ok {
		return nil, ErrNotFound
	}
	copyBody := append([]byte(nil), rec.Body...)
	return &Record{ID: rec.ID, RequestID: rec.RequestID, BatchID: rec.BatchID, Label: rec.Label, Body: copyBody}, nil
}

// GetByRequestID resolves a replay by client request id.
func (s *Store) GetByRequestID(requestID string) (*Record, error) {
	s.mu.RLock()
	id := s.byReq[requestID]
	s.mu.RUnlock()
	if id == "" {
		return nil, ErrNotFound
	}
	return s.Get(id)
}

// List returns records in insertion order (newest last).
func (s *Store) List() []*Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Record, 0, len(s.order))
	for _, id := range s.order {
		rec := s.byID[id]
		out = append(out, &Record{ID: rec.ID, RequestID: rec.RequestID, BatchID: rec.BatchID, Label: rec.Label, Body: rec.Body})
	}
	return out
}

// Count returns the number of independent records held.
func (s *Store) Count() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.order)
}

// SortedIDs exposes deterministic ordering for diff tooling.
func (s *Store) SortedIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := append([]string(nil), s.order...)
	sort.Strings(ids)
	return ids
}

func pad6(n int64) string {
	digits := []byte("000000")
	value := []byte{}
	for n > 0 {
		value = append([]byte{byte('0' + n%10)}, value...)
		n /= 10
	}
	if len(value) >= 6 {
		return string(value)
	}
	return string(digits[:6-len(value)]) + string(value)
}
