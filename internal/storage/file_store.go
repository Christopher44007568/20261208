package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// FileStore persists records as one JSON file each under dir/records and keeps
// uploaded originals read-only under dir/raw. A failed filesystem call is
// reported as ErrFault so callers can separate service faults from missing
// data.
type FileStore struct {
	mu      sync.Mutex
	dir     string
	records string
	raw     string
	clean   string
	// failWhenSet flips every backend error into ErrFault; tests use it to
	// simulate a broken storage service.
	faulty bool
}

func NewFileStore(dir string) (*FileStore, error) {
	s := &FileStore{
		dir:     dir,
		records: filepath.Join(dir, "records"),
		raw:     filepath.Join(dir, "raw"),
		clean:   filepath.Join(dir, "clean"),
	}
	for _, sub := range []string{s.records, s.raw, s.clean} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// SetFaulty toggles simulated backend failure for integration testing.
func (s *FileStore) SetFaulty(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faulty = v
}

func (s *FileStore) path(id string) string {
	return filepath.Join(s.records, id+".json")
}

func (s *FileStore) Create(rec Record) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.faulty {
		return Record{}, ErrFault
	}
	if _, err := os.Stat(s.path(rec.ID)); err == nil {
		return Record{}, ErrConflict
	}
	return rec, s.writeLocked(rec)
}

func (s *FileStore) Get(id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.faulty {
		return Record{}, ErrFault
	}
	data, err := os.ReadFile(s.path(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Record{}, ErrNotFound
		}
		return Record{}, ErrFault
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return Record{}, ErrFault
	}
	return rec, nil
}

func (s *FileStore) List() ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.faulty {
		return nil, ErrFault
	}
	entries, err := os.ReadDir(s.records)
	if err != nil {
		return nil, ErrFault
	}
	out := make([]Record, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.records, entry.Name()))
		if err != nil {
			return nil, ErrFault
		}
		var rec Record
		if err := json.Unmarshal(data, &rec); err != nil {
			return nil, ErrFault
		}
		out = append(out, rec)
	}
	return out, nil
}

// allowedTransitions defines the record state machine.
var allowedTransitions = map[Status]map[Status]bool{
	StatusSanitized: {
		StatusConfirmed: true,
		StatusCanceled:  true,
	},
	StatusConfirmed: {StatusCanceled: true},
	StatusCanceled:  {StatusConfirmed: true},
	StatusRejected:  {},
}

func (s *FileStore) Update(rec Record) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.faulty {
		return Record{}, ErrFault
	}
	existing, err := s.getLocked(rec.ID)
	if err != nil {
		return Record{}, err
	}
	if existing.Status != rec.Status && !allowedTransitions[existing.Status][rec.Status] {
		return Record{}, ErrConflict
	}
	return rec, s.writeLocked(rec)
}

func (s *FileStore) getLocked(id string) (Record, error) {
	data, err := os.ReadFile(s.path(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Record{}, ErrNotFound
		}
		return Record{}, ErrFault
	}
	var rec Record
	if err := json.Unmarshal(data, &rec); err != nil {
		return Record{}, ErrFault
	}
	return rec, nil
}

func (s *FileStore) writeLocked(rec Record) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return ErrFault
	}
	tmp := s.path(rec.ID) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return ErrFault
	}
	if err := os.Rename(tmp, s.path(rec.ID)); err != nil {
		return ErrFault
	}
	return nil
}

// WriteRaw persists the original upload read-only. It never mutates the input.
func (s *FileStore) WriteRaw(id string, raw []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.faulty {
		return "", ErrFault
	}
	path := filepath.Join(s.raw, id+".svg")
	if err := os.WriteFile(path, raw, 0o444); err != nil {
		return "", ErrFault
	}
	return path, nil
}

// WriteClean persists a cleaned SVG copy used by the main canvas.
func (s *FileStore) WriteClean(id string, clean []byte) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.faulty {
		return "", ErrFault
	}
	path := filepath.Join(s.clean, id+".svg")
	if err := os.WriteFile(path, clean, 0o644); err != nil {
		return "", ErrFault
	}
	return path, nil
}

// Dir returns the storage root, useful for serving raw/clean files.
func (s *FileStore) Dir() string { return s.dir }
