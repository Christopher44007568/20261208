// Package attribution stores frontend long-task attribution reports,
// partitioned by schema version so old results are never mixed into
// responses for the current version.
package attribution

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrVersionMismatch is returned when a report's schema version does not
// match the version bucket it is being written to.
var ErrVersionMismatch = errors.New("schema version mismatch")

// ErrNotFound is returned when no report exists for the requested
// version/session pair.
var ErrNotFound = errors.New("attribution report not found")

// Report is a frontend long-task attribution payload.
type Report struct {
	SchemaVersion string         `json:"schemaVersion"`
	SessionID     string         `json:"sessionId"`
	Epoch         int            `json:"epoch"`
	Type          string         `json:"type"`
	GeneratedAt   int64          `json:"generatedAt,omitempty"`
	Tasks         []TaskView     `json:"tasks,omitempty"`
	Events        []Event        `json:"events,omitempty"`
	Extra         map[string]any `json:"-"`
}

// TaskView is the viewable form of one long task: its start markers and
// its phases. DurationMs is nil when the phase was never sampled, so a
// real zero duration stays distinguishable from "uncollected".
type TaskView struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Status    string            `json:"status"`
	Markers   map[string]string `json:"markers"`
	StartedAt int64             `json:"startedAt"`
	EndedAt   int64             `json:"endedAt,omitempty"`
	Phases    []PhaseView       `json:"phases"`
}

// PhaseView is one viewable phase of a long task.
type PhaseView struct {
	Name       string `json:"name"`
	DurationMs *int64 `json:"durationMs"` // nil = uncollected, 0 = real zero
	Display    string `json:"display"`
}

// Event is a sampled event inside a session.
type Event struct {
	Type   string `json:"type"`
	At     int64  `json:"at"`
	TaskID string `json:"taskId,omitempty"`
	Data   any    `json:"data,omitempty"`
}

type sessionKey struct {
	version   string
	sessionID string
}

// Store keeps reports separated by schema version.
type Store struct {
	mu      sync.RWMutex
	reports map[sessionKey]Report
}

// NewStore creates an empty versioned store.
func NewStore() *Store {
	return &Store{reports: make(map[sessionKey]Report)}
}

// Put writes a report into the bucket for its declared schema version.
// A report whose SchemaVersion does not match the target version bucket is
// rejected, so old results can never be mixed into a newer bucket.
func (s *Store) Put(version string, report Report) error {
	if report.SchemaVersion != version {
		return fmt.Errorf("%w: bucket %q, report %q", ErrVersionMismatch, version, report.SchemaVersion)
	}
	if report.SessionID == "" {
		return errors.New("sessionId is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports[sessionKey{version: version, sessionID: report.SessionID}] = report
	return nil
}

// Get returns the report for one version/session pair. Data written under
// any other version is invisible here.
func (s *Store) Get(version, sessionID string) (Report, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	report, ok := s.reports[sessionKey{version: version, sessionID: sessionID}]
	if !ok {
		return Report{}, ErrNotFound
	}
	return report, nil
}

// List returns all session reports stored under one schema version only.
func (s *Store) List(version string) []Report {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Report, 0)
	for key, report := range s.reports {
		if key.version == version {
			out = append(out, report)
		}
	}
	return out
}

// Receipt is the commit receipt returned for uploaded actions/reports.
type Receipt struct {
	ReceiptID  string `json:"receiptId"`
	SessionID  string `json:"sessionId"`
	ReceivedAt int64  `json:"receivedAt"`
}

func newReceipt(sessionID string) Receipt {
	return Receipt{
		ReceiptID:  fmt.Sprintf("receipt-%d", time.Now().UnixNano()),
		SessionID:  sessionID,
		ReceivedAt: time.Now().UnixMilli(),
	}
}
