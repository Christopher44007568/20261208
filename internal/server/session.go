package server

import (
	"crypto/rand"
	"encoding/hex"
	"sync"

	"smeditor/internal/fsm"
)

// Session is one isolated editing workspace. Its RWMutex guarantees that
// concurrent requests for the same session are serialized while distinct
// sessions never share mutable state.
type Session struct {
	ID        string
	mu        sync.Mutex
	project   *fsm.Project
	analyzer  *fsm.Analyzer
	unmapped  []fsm.Unmapped
	published bool
	opLog     []fsm.Op
}

// Store holds all sessions. The store mutex only protects the session map
// itself; per-session work happens under the session's own lock.
type Store struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

func NewStore() *Store {
	return &Store{sessions: map[string]*Session{}}
}

func (s *Store) Create(project *fsm.Project) *Session {
	id := newID()
	session := &Session{
		ID:       id,
		project:  project,
		analyzer: fsm.NewAnalyzer(project),
		unmapped: []fsm.Unmapped{},
		opLog:    []fsm.Op{},
	}
	s.mu.Lock()
	s.sessions[id] = session
	s.mu.Unlock()
	return session
}

func (s *Store) Get(id string) (*Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, ok := s.sessions[id]
	return session, ok
}

// Lock serializes every request touching this session. Distinct sessions
// keep independent locks, so work on different sessions still runs in
// parallel and never shares mutable state.
func (s *Session) Lock() { s.mu.Lock() }

func (s *Session) Unlock() { s.mu.Unlock() }

func (s *Session) Project() *fsm.Project        { return s.project }
func (s *Session) SetProject(p *fsm.Project)    { s.project = p }
func (s *Session) Analyzer() *fsm.Analyzer      { return s.analyzer }
func (s *Session) Unmapped() []fsm.Unmapped     { return s.unmapped }
func (s *Session) SetUnmapped(u []fsm.Unmapped) { s.unmapped = u }
func (s *Session) Published() bool              { return s.published }
func (s *Session) SetPublished(v bool)          { s.published = v }
func (s *Session) AppendOp(op fsm.Op)           { s.opLog = append(s.opLog, op) }
func (s *Session) OpLog() []fsm.Op              { return s.opLog }

func newID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
