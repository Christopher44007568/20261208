package handler

import (
	"sync"

	"hiertable/internal/table"
)

// Manager owns one Store per session ID. Sessions never share state: each
// gets its own Store with its own mutex and undo stack, satisfying concurrent
// isolation between users/tabs.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*table.Store
}

func NewManager() *Manager {
	return &Manager{sessions: map[string]*table.Store{}}
}

func (m *Manager) Get(id string) (*table.Store, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[id]
	return s, ok
}

func (m *Manager) GetOrCreate(id string) *table.Store {
	m.mu.RLock()
	if s, ok := m.sessions[id]; ok {
		m.mu.RUnlock()
		return s
	}
	m.mu.RUnlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[id]; ok {
		return s
	}
	s := table.NewStore(table.DefaultColumns(), table.SeedRecords())
	m.sessions[id] = s
	return s
}

// Reset drops a session's state and starts from an empty table. The response
// is the canonical "empty result" sample: zero records, defined columns, an
// empty aggregate list and version 0.
func (m *Manager) Reset(id string) *table.Store {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := table.NewStore(table.DefaultColumns(), nil)
	m.sessions[id] = s
	return s
}

// EmptyTable is the documented empty-result sample payload.
func EmptyTable() table.Table {
	return table.Table{
		Records:    []*table.Record{},
		Columns:    table.DefaultColumns(),
		Aggregates: []table.Aggregate{},
		Paths:      map[string]string{},
		Version:    0,
	}
}
