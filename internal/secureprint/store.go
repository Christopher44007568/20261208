package secureprint

import (
	"encoding/json"
	"errors"
	"sync"
)

// ErrNotFound is returned for unknown document or snapshot ids.
var ErrNotFound = errors.New("record not found")

// Store is the concurrency-safe document and snapshot repository.
type Store struct {
	mu        sync.RWMutex
	documents map[string]*Document
	snapshots map[string]*Snapshot
}

func NewStore() *Store {
	return &Store{
		documents: make(map[string]*Document),
		snapshots: make(map[string]*Snapshot),
	}
}

func (s *Store) PutDocument(doc *Document) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.documents[doc.ID] = cloneDocument(doc)
}

func (s *Store) GetDocument(id string) (*Document, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	doc, ok := s.documents[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneDocument(doc), nil
}

// BumpRevision simulates a concurrent edit by another user.
func (s *Store) BumpRevision(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, ok := s.documents[id]
	if !ok {
		return ErrNotFound
	}
	doc.Revision++
	return nil
}

func (s *Store) PutSnapshot(snap *Snapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshots[snap.Version] = snap
}

func (s *Store) GetSnapshot(version string) (*Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snap, ok := s.snapshots[version]
	if !ok {
		return nil, ErrNotFound
	}
	return snap, nil
}

func cloneDocument(doc *Document) *Document {
	payload, _ := json.Marshal(doc)
	var copy Document
	_ = json.Unmarshal(payload, &copy)
	return &copy
}
