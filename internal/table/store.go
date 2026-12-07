package table

import (
	"maps"
	"sort"
	"sync"
)

// Snapshot is a deep, immutable-ish copy of the editable state. Undo restores
// a snapshot verbatim, which also restores the original hierarchy.
type Snapshot struct {
	Records map[string]*Record
	Version int
}

// Store is one editing session. Every mutating call holds mu for its whole
// duration, so concurrent requests against the same session are serialized and
// never observe a half-applied (half-moved) structure. Distinct sessions have
// distinct Store instances and are fully isolated.
type Store struct {
	mu      sync.Mutex
	records map[string]*Record
	columns []*Column
	version int
	aggs    aggCache

	// Undo stack; one entry per completed mutating operation.
	undo []Snapshot

	// cancelled marks the in-flight flow as cancelled by the user.
	cancelled bool

	// idCounter seeds generated IDs.
	idCounter int
}

func NewStore(cols []*Column, seed []*Record) *Store {
	s := &Store{records: map[string]*Record{}}
	s.columns = cloneColumns(cols)
	for _, r := range seed {
		s.records[r.ID] = cloneRecord(r)
	}
	s.aggs = recomputeAll(s.records, s.columns)
	return s
}

func (s *Store) Lock()   { s.mu.Lock() }
func (s *Store) Unlock() { s.mu.Unlock() }

func (s *Store) Version() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// pushUndo captures the current state before a mutation.
func (s *Store) pushUndo() {
	recs := make(map[string]*Record, len(s.records))
	for id, r := range s.records {
		recs[id] = cloneRecord(r)
	}
	s.undo = append(s.undo, Snapshot{Records: recs, Version: s.version})
}

// restoreSnapshot rolls every field of the editable state back.
func (s *Store) restoreSnapshot(snap Snapshot) {
	recs := make(map[string]*Record, len(snap.Records))
	for id, r := range snap.Records {
		recs[id] = cloneRecord(r)
	}
	s.records = recs
	s.version = snap.Version
	s.aggs = recomputeAll(s.records, s.columns)
}

func cloneRecord(r *Record) *Record {
	cp := *r
	cp.Values = maps.Clone(r.Values)
	if r.Refs != nil {
		cp.Refs = append([]string(nil), r.Refs...)
	}
	return &cp
}

func cloneColumns(cols []*Column) []*Column {
	out := make([]*Column, len(cols))
	for i, c := range cols {
		cp := *c
		out[i] = &cp
	}
	return out
}

// Snapshot returns a consistent deep copy for read-side serialization.
func (s *Store) Snapshot() ([]*Record, []*Column, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs := make([]*Record, 0, len(s.records))
	for _, r := range s.records {
		recs = append(recs, cloneRecord(r))
	}
	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].ParentID != recs[j].ParentID {
			return recs[i].ParentID < recs[j].ParentID
		}
		return recs[i].ChildOrder < recs[j].ChildOrder
	})
	return recs, cloneColumns(s.columns), s.version
}

func (s *Store) get(id string) (*Record, bool) {
	r, ok := s.records[id]
	return r, ok
}
