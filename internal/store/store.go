// Package store holds the sample server-side state used by the clipboard
// capability fallback demo. Every mutating response carries an incremented
// version so clients and repeatable tests can tell whether a local draft has
// actually been synchronized.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"sync"
)

// WriteRecord describes one clipboard write that the client reported.
type WriteRecord struct {
	Format string `json:"format"`
	Source string `json:"source"`
}

// Entry is the server-side projection of one clipboard fallback surface.
type Entry struct {
	Draft     string        `json:"draft"`
	Synced    bool          `json:"synced"`
	Version   int64         `json:"version"`
	WriteLog  []WriteRecord `json:"writeLog"`
	contentID string
}

func hashContent(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// Store is a goroutine-safe in-memory store.
type Store struct {
	mu      sync.Mutex
	entries map[string]*Entry
	version int64
	history map[int64]map[string]Entry
}

// New creates an empty store.
func New() *Store {
	return &Store{
		entries: make(map[string]*Entry),
		history: make(map[int64]map[string]Entry),
	}
}

func cloneRecords(in []WriteRecord) []WriteRecord {
	if len(in) == 0 {
		return []WriteRecord{}
	}
	out := make([]WriteRecord, len(in))
	copy(out, in)
	return out
}

func (s *Store) snapshotLocked(entry *Entry) Entry {
	return Entry{
		Draft:     entry.Draft,
		Synced:    entry.Synced,
		Version:   entry.Version,
		WriteLog:  cloneRecords(entry.WriteLog),
		contentID: entry.contentID,
	}
}

// commitLocked advances the global version, stamps the entry and keeps an
// immutable checkpoint of every entry at that version for history lookups.
func (s *Store) commitLocked(entry *Entry) Entry {
	s.version++
	entry.Version = s.version
	snapshot := s.snapshotLocked(entry)
	s.history[s.version] = map[string]Entry{}
	for id, current := range s.entries {
		s.history[s.version][id] = s.snapshotLocked(current)
	}
	return snapshot
}

// UpsertDraft stores a local draft. A draft is never considered synced on its
// own: callers must invoke Sync once the server accepts the content.
func (s *Store) UpsertDraft(id, content string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[id]
	if !ok {
		entry = &Entry{WriteLog: []WriteRecord{}}
		s.entries[id] = entry
	}
	contentID := hashContent(content)
	idempotentReplay := ok && entry.contentID == contentID && !entry.Synced

	entry.Draft = content
	entry.Synced = false
	entry.contentID = contentID
	if !idempotentReplay {
		s.commitLocked(entry)
	}
	return s.snapshotLocked(entry), idempotentReplay
}

// Sync marks the stored draft as synchronized with the server. Re-syncing the
// same content is an idempotent replay and does not bump the version.
func (s *Store) Sync(id, content string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[id]
	if !ok {
		entry = &Entry{WriteLog: []WriteRecord{}}
		s.entries[id] = entry
	}
	contentID := hashContent(content)
	idempotentReplay := ok && entry.contentID == contentID && entry.Synced

	entry.Draft = content
	entry.contentID = contentID
	entry.Synced = true
	if !idempotentReplay {
		s.commitLocked(entry)
	}
	return s.snapshotLocked(entry), idempotentReplay
}

// AppendWrite records the format and source of a clipboard write.
func (s *Store) AppendWrite(id string, record WriteRecord) Entry {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[id]
	if !ok {
		entry = &Entry{WriteLog: []WriteRecord{}}
		s.entries[id] = entry
	}
	entry.WriteLog = append(entry.WriteLog, record)
	return s.commitLocked(entry)
}

// Get returns a snapshot of one entry. A missing entry reports version 0.
func (s *Store) Get(id string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[id]
	if !ok {
		return Entry{WriteLog: []WriteRecord{}, Version: s.version}, false
	}
	return s.snapshotLocked(entry), true
}

// AtVersion returns the immutable checkpoint of every entry at the given
// version, supporting repeatable history/checkpoint assertions.
func (s *Store) AtVersion(version int64) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()

	checkpoint, ok := s.history[version]
	if !ok {
		return []Entry{}
	}
	out := make([]Entry, 0)
	ids := make([]string, 0, len(checkpoint))
	for id := range checkpoint {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		out = append(out, checkpoint[id])
	}
	return out
}
