package store

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Template is an editable preview template.
type Template struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Version   int       `json:"version"`
}

// Record is an immutable, read-only audit entry. Records are append-only and
// never mutate a previously stored request identity.
type Record struct {
	ID           string    `json:"id"`
	RequestID    string    `json:"requestId"`
	Operation    string    `json:"operation"`
	TemplateID   string    `json:"templateId"`
	Status       string    `json:"status"`
	Attempt      int       `json:"attempt"`
	ErrorMessage string    `json:"errorMessage,omitempty"`
	Line         int       `json:"line,omitempty"`
	Col          int       `json:"col,omitempty"`
	Expr         string    `json:"expr,omitempty"`
	Snapshot     string    `json:"snapshot,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
}

// requestSnapshot preserves the original payload so a retry keeps the same
// request identity even if the client reconnects.
type requestSnapshot struct {
	operation  string
	templateID string
	payload    []byte
	failOnce   bool
	attempts   int
	recordIDs  []string
}

// Store is the in-memory application state.
type Store struct {
	mu        sync.RWMutex
	templates map[string]*Template
	order     []string
	records   []*Record
	requests  map[string]*requestSnapshot
}

func New() *Store {
	return &Store{
		templates: make(map[string]*Template),
		requests:  make(map[string]*requestSnapshot),
	}
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

// CreateTemplate stores a new template.
func (s *Store) CreateTemplate(name, source string) *Template {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	tpl := &Template{
		ID:        newID("tpl"),
		Name:      name,
		Source:    source,
		CreatedAt: now,
		UpdatedAt: now,
		Version:   1,
	}
	s.templates[tpl.ID] = tpl
	s.order = append(s.order, tpl.ID)
	return cloneTemplate(tpl)
}

// UpdateTemplate replaces the editable source/name and bumps the version.
func (s *Store) UpdateTemplate(id, name, source string) (*Template, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tpl, ok := s.templates[id]
	if !ok {
		return nil, false
	}
	tpl.Name = name
	tpl.Source = source
	tpl.Version++
	tpl.UpdatedAt = time.Now().UTC()
	return cloneTemplate(tpl), true
}

// GetTemplate returns a copy of one template.
func (s *Store) GetTemplate(id string) (*Template, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tpl, ok := s.templates[id]
	if !ok {
		return nil, false
	}
	return cloneTemplate(tpl), true
}

// ListTemplates returns all templates in creation order.
func (s *Store) ListTemplates() []*Template {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Template, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, cloneTemplate(s.templates[id]))
	}
	return out
}

func cloneTemplate(t *Template) *Template {
	cp := *t
	return &cp
}
