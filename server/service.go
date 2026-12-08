package server

import (
	"fmt"
	"sync"
	"time"
)

// CallLog describes one attempt to the mock async endpoint so the UI can
// reconstruct which call timed out and how the retry differed.
type CallLog struct {
	ID       int       `json:"id"`
	Session  string    `json:"session"`
	Endpoint string    `json:"endpoint"`
	Attempt  int       `json:"attempt"`
	TimedOut bool      `json:"timedOut"`
	Status   int       `json:"status"`
	DelayMS  int       `json:"delayMs"`
	At       time.Time `json:"at"`
}

// Service is the in-memory state machine backing the mock server.
//
// The first /api/async call inside a session sleeps past the client timeout
// (a "one-shot timeout"). Every later call returns quickly. Replay resets the
// flag so the replayed scenario reproduces the timeout exactly once again,
// which makes comparing two runs straightforward.
type Service struct {
	mu sync.Mutex

	timeoutDelayMS int
	normalDelayMS  int

	callSeq   int
	logs      []CallLog
	sessions  map[string]int  // session -> number of calls seen
	timeoutOn map[string]bool // session -> timeout still pending
}

func NewService(timeoutDelayMS, normalDelayMS int) *Service {
	return &Service{
		timeoutDelayMS: timeoutDelayMS,
		normalDelayMS:  normalDelayMS,
		sessions:       make(map[string]int),
		timeoutOn:      make(map[string]bool),
	}
}

// SessionStatus is the JSON view returned to the dashboard.
type SessionStatus struct {
	Session        string    `json:"session"`
	Calls          int       `json:"calls"`
	TimeoutPending bool      `json:"timeoutPending"`
	Replays        int       `json:"replays"`
	LastActivityAt time.Time `json:"lastActivityAt"`
}

func (s *Service) ensureLocked(session string) {
	if _, ok := s.sessions[session]; !ok {
		s.sessions[session] = 0
		s.timeoutOn[session] = true
	}
}

// Replay clears the one-shot timeout flag for a scenario so it fires again
// exactly once, and wipes that session's old call logs (old session cleanup).
func (s *Service) Replay(session string) SessionStatus {
	s.mu.Lock()
	defer s.mu.Unlock()

	filtered := make([]CallLog, 0, len(s.logs))
	replays := 0
	for _, entry := range s.logs {
		if entry.Session == session {
			replays++
			continue
		}
		filtered = append(filtered, entry)
	}
	s.logs = filtered

	s.sessions[session] = 0
	s.timeoutOn[session] = true
	return s.statusLocked(session)
}

// Reset wipes every session and call log.
func (s *Service) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = nil
	s.sessions = make(map[string]int)
	s.timeoutOn = make(map[string]bool)
	s.callSeq = 0
}

func (s *Service) Status(session string) SessionStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked(session)
}

func (s *Service) statusLocked(session string) SessionStatus {
	s.ensureLocked(session)
	replays := 0
	var last time.Time
	for _, entry := range s.logs {
		if entry.Session == session {
			replays++
			last = entry.At
		}
	}
	return SessionStatus{
		Session:        session,
		Calls:          s.sessions[session],
		TimeoutPending: s.timeoutOn[session],
		Replays:        replays,
		LastActivityAt: last,
	}
}

// Logs returns a defensive copy of all recorded calls.
func (s *Service) Logs() []CallLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CallLog, len(s.logs))
	copy(out, s.logs)
	return out
}

// Plan describes what the next call should do.
type Plan struct {
	TimedOut bool
	Delay    time.Duration
	Status   int
}

// NextCall reserves the next call for a session and returns whether it must
// sleep long enough to trigger a client-side timeout.
func (s *Service) NextCall(session, endpoint string) Plan {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ensureLocked(session)
	s.sessions[session]++
	attempt := s.sessions[session]

	timedOut := s.timeoutOn[session]
	s.timeoutOn[session] = false

	delayMS := s.normalDelayMS
	status := 200
	if timedOut {
		delayMS = s.timeoutDelayMS
		status = 504
	}

	s.callSeq++
	s.logs = append(s.logs, CallLog{
		ID:       s.callSeq,
		Session:  session,
		Endpoint: endpoint,
		Attempt:  attempt,
		TimedOut: timedOut,
		Status:   status,
		DelayMS:  delayMS,
		At:       time.Now().UTC(),
	})

	return Plan{
		TimedOut: timedOut,
		Delay:    time.Duration(delayMS) * time.Millisecond,
		Status:   status,
	}
}

func (s *Service) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fmt.Sprintf("Service{sessions=%d, logs=%d}", len(s.sessions), len(s.logs))
}
