package freeze

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrSessionNotFound = errors.New("session not found")
	ErrRecordNotFound  = errors.New("record not found")
	ErrReasonNotFound  = errors.New("reason not found")
)

// Store keeps sessions and records in memory. Records are returned in
// call order (monotonic Seq) and every mutation is concurrency safe.
type Store struct {
	mu       sync.Mutex
	nextID   int
	sessions map[string]*Session
	records  map[string]*Record
	bySource map[string]map[string]string // sessionID -> source -> recordID
	order    map[string][]string          // sessionID -> recordIDs in call order
}

func NewStore() *Store {
	return &Store{
		sessions: make(map[string]*Session),
		records:  make(map[string]*Record),
		bySource: make(map[string]map[string]string),
		order:    make(map[string][]string),
	}
}

func (s *Store) genID(prefix string) string {
	s.nextID++
	return fmt.Sprintf("%s-%06d", prefix, s.nextID)
}

// CreateSession starts a new session for a scene switch.
func (s *Store) CreateSession(scene string) Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := Session{ID: s.genID("sess"), Scene: scene, CreatedAt: time.Now().UTC()}
	s.sessions[sess.ID] = &sess
	return sess
}

// ListSessions returns sessions in creation order.
func (s *Store) ListSessions() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		out = append(out, *sess)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

// AddRecordInput carries the probe-reported freeze analysis payload.
type AddRecordInput struct {
	Source          string
	SkippedProps    []SkippedProp
	SkippedContexts []SkippedContext
	CacheBoundaries []CacheBoundary
	Reasons         []Reason
}

// AddRecord stores a new analysis record. If the same source already
// has a record in this session (e.g. the page became visible again and
// the probe re-reported), the existing record is returned with
// created=false so the caller can mark it deduplicated.
func (s *Store) AddRecord(sessionID string, in AddRecordInput) (Record, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[sessionID]; !ok {
		return Record{}, false, ErrSessionNotFound
	}
	if s.bySource[sessionID] == nil {
		s.bySource[sessionID] = make(map[string]string)
	}
	if id, dup := s.bySource[sessionID][in.Source]; dup {
		return *s.records[id], false, nil
	}
	now := time.Now().UTC()
	rec := &Record{
		ID:              s.genID("rec"),
		SessionID:       sessionID,
		Seq:             len(s.order[sessionID]) + 1,
		Source:          in.Source,
		Status:          StatusOpen,
		SkippedProps:    orEmpty(in.SkippedProps),
		SkippedContexts: orEmpty(in.SkippedContexts),
		CacheBoundaries: orEmpty(in.CacheBoundaries),
		History:         []HistoryEntry{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	for i := range in.Reasons {
		r := in.Reasons[i]
		if r.ID == "" {
			r.ID = fmt.Sprintf("%s-r%d", rec.ID, i+1)
		}
		rec.Reasons = append(rec.Reasons, r)
	}
	if rec.Reasons == nil {
		rec.Reasons = []Reason{}
	}
	s.records[rec.ID] = rec
	s.bySource[sessionID][in.Source] = rec.ID
	s.order[sessionID] = append(s.order[sessionID], rec.ID)
	return *rec, true, nil
}

// ListRecords returns the session records in call order.
func (s *Store) ListRecords(sessionID string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[sessionID]; !ok {
		return nil, ErrSessionNotFound
	}
	out := make([]Record, 0, len(s.order[sessionID]))
	for _, id := range s.order[sessionID] {
		out = append(out, *s.records[id])
	}
	return out, nil
}

// GetRecord returns one record by ID.
func (s *Store) GetRecord(sessionID, recordID string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[recordID]
	if !ok || rec.SessionID != sessionID {
		return Record{}, ErrRecordNotFound
	}
	return *rec, nil
}

// Recompute attaches a before/after render-count comparison for a
// subtree-only recompute to the record.
func (s *Store) Recompute(sessionID, recordID string, cmp RenderCompare) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[recordID]
	if !ok || rec.SessionID != sessionID {
		return Record{}, ErrRecordNotFound
	}
	cmp.RecomputedAt = time.Now().UTC()
	rec.Compare = &cmp
	rec.Status = StatusRecomputed
	rec.UpdatedAt = cmp.RecomputedAt
	return *rec, nil
}

// FixReasons marks reasons as fixed. Fixed reasons stay on the record
// and are additionally copied into History so old causes remain
// visible after the fix.
func (s *Store) FixReasons(sessionID, recordID string, reasonIDs []string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[recordID]
	if !ok || rec.SessionID != sessionID {
		return Record{}, ErrRecordNotFound
	}
	want := make(map[string]bool, len(reasonIDs))
	for _, id := range reasonIDs {
		want[id] = true
	}
	now := time.Now().UTC()
	matched := false
	for i := range rec.Reasons {
		r := &rec.Reasons[i]
		if !want[r.ID] || r.Fixed {
			continue
		}
		matched = true
		r.Fixed = true
		r.FixedAt = &now
		rec.History = append(rec.History, HistoryEntry{Reason: *r, Event: "fixed", At: now})
	}
	if !matched {
		return Record{}, ErrReasonNotFound
	}
	rec.Status = StatusFixed
	rec.UpdatedAt = now
	return *rec, nil
}

func orEmpty[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}
