package mockapi

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Scenario describes how the mock API should fail before it starts succeeding.
type Scenario struct {
	// FailTimes is the number of consecutive failing responses per (session, key).
	FailTimes int
	// Status is the HTTP status used for failing responses (0 means network error).
	Status int
	// Latency is added to every response to simulate network cost.
	Latency time.Duration
}

// keyState tracks the remaining failures for one (session, resource key) pair.
type keyState struct {
	remaining int
	succeeded bool
}

// Store holds per-session failure state. Every session owns an isolated map,
// so concurrent clients using different session IDs never observe each other's
// retry progression.
type Store struct {
	mu        sync.Mutex
	sessions  map[string]map[string]*keyState
	scenarios map[string]Scenario
}

// NewStore creates an empty session store.
func NewStore() *Store {
	return &Store{
		sessions:  make(map[string]map[string]*keyState),
		scenarios: make(map[string]Scenario),
	}
}

// SetScenario registers (or replaces) the failure scenario for a resource key.
func (s *Store) SetScenario(key string, sc Scenario) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scenarios[key] = sc
}

// ResetSession drops all state for one session.
func (s *Store) ResetSession(session string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, session)
}

// Acquire consumes one attempt for (session, key). It returns true when this
// attempt must fail, plus the configured failure status.
func (s *Store) Acquire(session, key string) (bool, int, Scenario) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sc, ok := s.scenarios[key]
	if !ok {
		return false, 0, sc
	}
	bucket, ok := s.sessions[session]
	if !ok {
		bucket = make(map[string]*keyState)
		s.sessions[session] = bucket
	}
	st, ok := bucket[key]
	if !ok {
		st = &keyState{remaining: sc.FailTimes}
		bucket[key] = st
	}
	if st.succeeded {
		return false, 0, sc
	}
	if st.remaining > 0 {
		st.remaining--
		return true, sc.Status, sc
	}
	st.succeeded = true
	return false, 0, sc
}

// SessionStats is a concurrency-safe snapshot used by tests and debug routes.
type SessionStats struct {
	Session string    `json:"session"`
	Keys    []KeyStat `json:"keys"`
}

// KeyStat reports the observed retry state for one resource key.
type KeyStat struct {
	Key       string `json:"key"`
	Remaining int    `json:"remaining"`
	Succeeded bool   `json:"succeeded"`
}

// Stats returns a snapshot for one session.
func (s *Store) Stats(session string) SessionStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := SessionStats{Session: session}
	for key, st := range s.sessions[session] {
		out.Keys = append(out.Keys, KeyStat{
			Key:       key,
			Remaining: st.remaining,
			Succeeded: st.succeeded,
		})
	}
	return out
}

// NewSessionID returns an opaque random session identifier.
func NewSessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
