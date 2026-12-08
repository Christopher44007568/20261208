// Package staging keeps fallback-lab work in progress as staging records
// that carry a task identity. Records survive deletion of the originating
// source object (marked orphaned rather than removed), can be resumed, and
// optionally persist to disk as JSON.
package staging

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	StatusDraft     = "draft"
	StatusOrphaned  = "orphaned" // source object deleted; still resumable
	StatusResumed   = "resumed"
	StatusSubmitted = "submitted"
)

var ErrNotFound = errors.New("staging: record not found")

type Record struct {
	TaskID     string         `json:"taskId"`
	SourceID   string         `json:"sourceId"`
	Payload    map[string]any `json:"payload"`
	Status     string         `json:"status"`
	Rev        int            `json:"rev"`
	CreatedAt  time.Time      `json:"createdAt"`
	UpdatedAt  time.Time      `json:"updatedAt"`
	ResumedAt  *time.Time     `json:"resumedAt,omitempty"`
	History    []Event        `json:"history"`
}

type Event struct {
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail,omitempty"`
}

type Store struct {
	mu      sync.RWMutex
	records map[string]*Record
	file    string
	fileMu  sync.Mutex
}

// NewStore creates a store. If file is non-empty the snapshot is loaded
// from disk and every mutation is persisted.
func NewStore(file string) (*Store, error) {
	s := &Store{records: map[string]*Record{}, file: file}
	if file == "" {
		return s, nil
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
}
	var snap []*Record
	if err := json.Unmarshal(data, &snap); err != nil {
		return nil, err
	}
	for _, rec := range snap {
		if rec.Payload == nil {
			rec.Payload = map[string]any{}
		}
		s.records[rec.TaskID] = rec
	}
	return s, nil
}

func validID(id string) bool {
	id = strings.TrimSpace(id)
	return id != "" && len(id) <= 128 && !strings.ContainsAny(id, "/?#")
}

// Create inserts a new staging record keyed by its task identity.
func (s *Store) Create(rec Record) (*Record, error) {
	if !validID(rec.TaskID) || !validID(rec.SourceID) {
		return nil, errors.New("staging: invalid taskId or sourceId")
	}
	if rec.Payload == nil {
		rec.Payload = map[string]any{}
	}
	now := time.Now().UTC()
	rec.Status = StatusDraft
	rec.Rev = 1
	rec.CreatedAt = now
	rec.UpdatedAt = now
	rec.History = []Event{{At: now, Kind: "created", Detail: rec.SourceID}}

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.records[rec.TaskID]; exists {
		return nil, errors.New("staging: taskId already exists")
	}
	stored := rec
	s.records[rec.TaskID] = &stored
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return s.clone(&stored), nil
}

func (s *Store) Get(taskID string) (*Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.records[taskID]
	if !ok {
		return nil, ErrNotFound
	}
	return s.clone(rec), nil
}

// UpdatePayload merges fields into the record payload and bumps the revision.
func (s *Store) UpdatePayload(taskID string, patch map[string]any) (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[taskID]
	if !ok {
		return nil, ErrNotFound
	}
	now := time.Now().UTC()
	for k, v := range patch {
		rec.Payload[k] = v
	}
	rec.Rev++
	rec.UpdatedAt = now
	rec.History = append(rec.History, Event{At: now, Kind: "updated"})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return s.clone(rec), nil
}

// MarkSourceDeleted marks every record tied to a deleted source object as
// orphaned. The records are intentionally retained so work can resume later.
func (s *Store) MarkSourceDeleted(sourceID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	n := 0
	for _, rec := range s.records {
		if rec.SourceID == sourceID && rec.Status != StatusSubmitted {
			rec.Status = StatusOrphaned
			rec.Rev++
			rec.UpdatedAt = now
			rec.History = append(rec.History, Event{At: now, Kind: "source-deleted", Detail: sourceID})
			n++
		}
	}
	if n > 0 {
		if err := s.persistLocked(); err != nil {
			return 0, err
		}
	}
	return n, nil
}

// Resume continues an orphaned (or draft) record without losing its payload.
func (s *Store) Resume(taskID string) (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[taskID]
	if !ok {
		return nil, ErrNotFound
	}
	now := time.Now().UTC()
	rec.Status = StatusResumed
	rec.Rev++
	rec.UpdatedAt = now
	rec.ResumedAt = &now
	rec.History = append(rec.History, Event{At: now, Kind: "resumed"})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return s.clone(rec), nil
}

func (s *Store) Submit(taskID string) (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[taskID]
	if !ok {
		return nil, ErrNotFound
	}
	now := time.Now().UTC()
	rec.Status = StatusSubmitted
	rec.Rev++
	rec.UpdatedAt = now
	rec.History = append(rec.History, Event{At: now, Kind: "submitted"})
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return s.clone(rec), nil
}

func (s *Store) List() []*Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Record, 0, len(s.records))
	for _, rec := range s.records {
		out = append(out, s.clone(rec))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TaskID < out[j].TaskID })
	return out
}

func (s *Store) clone(rec *Record) *Record {
	cp := *rec
	cp.Payload = map[string]any{}
	for k, v := range rec.Payload {
		cp.Payload[k] = v
	}
	cp.History = append([]Event(nil), rec.History...)
	return &cp
}

// persistLocked writes the snapshot. Caller must hold s.mu (read lock is
// sufficient since the store mutex guards the in-memory graph).
func (s *Store) persistLocked() error {
	if s.file == "" {
		return nil
	}
	snap := make([]*Record, 0, len(s.records))
	for _, rec := range s.records {
		snap = append(snap, rec)
	}
	sort.Slice(snap, func(i, j int) bool { return snap[i].TaskID < snap[j].TaskID })

	s.fileMu.Lock()
	defer s.fileMu.Unlock()
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.file)
}
