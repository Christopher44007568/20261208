package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrCorrupt indicates a snapshot file exists but cannot be parsed. Corrupt
// snapshots are never repaired or overwritten implicitly: callers surface the
// error and may only remove the file explicitly.
var ErrCorrupt = errors.New("snapshot is corrupt and cannot be recovered")

// ErrNotFound is returned when no snapshot has the requested name.
var ErrNotFound = errors.New("snapshot not found")

const snapshotExt = ".snapshot.json"

// Meta is the lightweight listing entry for a snapshot.
type Meta struct {
	Name        string    `json:"name"`
	CreatedAt   time.Time `json:"createdAt"`
	EntityCount int       `json:"entityCount"`
	Version     string    `json:"version"`
	Corrupt     bool      `json:"corrupt"`
}

// Store persists snapshots as independent JSON files inside one directory.
// Writes are atomic (temp file + rename) so a crash never leaves a partial
// snapshot behind. The store is safe for concurrent use.
type Store struct {
	dir string
	mu  sync.RWMutex
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create snapshot directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

func fileName(name string) string {
	return filepath.FromSlash(filepath.Clean("/"+name)) + snapshotExt
}

var validNameChars = regexp.MustCompile(`^[\p{L}\p{N} ._-]+$`)

// validateName keeps every snapshot inside the store directory: no path
// separators, no "." / ".." and no filesystem-unfriendly characters.
func validateName(name string) error {
	if name == "." || name == ".." {
		return fmt.Errorf("invalid snapshot name %q", name)
	}
	if !validNameChars.MatchString(name) {
		return fmt.Errorf("invalid snapshot name %q: letters, digits, spaces, '.', '_' and '-' only", name)
	}
	return nil
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, fileName(name))
}

// Save writes a new snapshot. CreatedAt is stamped here and the content
// version hash is returned.
func (s *Store) Save(name string, entities []Entity) (Snapshot, string, error) {
	if strings.TrimSpace(name) == "" {
		return Snapshot{}, "", errors.New("snapshot name must not be empty")
	}
	if err := validateName(name); err != nil {
		return Snapshot{}, "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	snap := Snapshot{
		Name:      name,
		CreatedAt: time.Now().UTC(),
		Entities:  entities,
	}
	payload, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return Snapshot{}, "", fmt.Errorf("encode snapshot: %w", err)
	}

	target := s.path(name)
	tmp, err := os.CreateTemp(s.dir, ".tmp-*"+snapshotExt)
	if err != nil {
		return Snapshot{}, "", fmt.Errorf("stage snapshot: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return Snapshot{}, "", fmt.Errorf("write snapshot: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return Snapshot{}, "", fmt.Errorf("flush snapshot: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return Snapshot{}, "", fmt.Errorf("finish snapshot: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return Snapshot{}, "", fmt.Errorf("commit snapshot: %w", err)
	}

	return snap, Version(snap), nil
}

// Load reads and parses one snapshot. A file that cannot be parsed returns
// ErrCorrupt; a missing file returns ErrNotFound.
func (s *Store) Load(name string) (Snapshot, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	payload, err := os.ReadFile(s.path(name))
	if err != nil {
		if os.IsNotExist(err) {
			return Snapshot{}, "", ErrNotFound
		}
		return Snapshot{}, "", fmt.Errorf("read snapshot %q: %w", name, err)
	}

	var snap Snapshot
	if err := json.Unmarshal(payload, &snap); err != nil {
		return Snapshot{}, "", fmt.Errorf("%w: %s: %v", ErrCorrupt, name, err)
	}
	if snap.Name == "" || snap.Entities == nil {
		return Snapshot{}, "", fmt.Errorf("%w: %s: missing required fields", ErrCorrupt, name)
	}
	return snap, Version(snap), nil
}

// Delete removes one snapshot file. Corrupt snapshots may be removed this way
// even though they cannot be loaded.
func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.Remove(s.path(name)); err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return fmt.Errorf("delete snapshot %q: %w", name, err)
	}
	return nil
}

// List returns metadata for every snapshot, newest first. Corrupt files are
// still listed with Corrupt=true instead of being hidden.
func (s *Store) List() ([]Meta, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("list snapshots: %w", err)
	}

	metas := make([]Meta, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), snapshotExt) {
			continue
		}
		meta, err := s.readMeta(entry.Name())
		if err != nil {
			name := strings.TrimSuffix(entry.Name(), snapshotExt)
			metas = append(metas, Meta{Name: name, Corrupt: true})
			continue
		}
		metas = append(metas, meta)
	}

	sort.Slice(metas, func(i, j int) bool {
		return metas[i].CreatedAt.After(metas[j].CreatedAt)
	})
	return metas, nil
}

func (s *Store) readMeta(file string) (Meta, error) {
	payload, err := os.ReadFile(filepath.Join(s.dir, file))
	if err != nil {
		return Meta{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(payload, &snap); err != nil || snap.Name == "" || snap.Entities == nil {
		return Meta{}, ErrCorrupt
	}
	return Meta{
		Name:        snap.Name,
		CreatedAt:   snap.CreatedAt,
		EntityCount: len(snap.Entities),
		Version:     Version(snap),
	}, nil
}

// Version is the stable content hash of a snapshot. It is computed from
// compact canonical JSON so formatting differences do not matter.
func Version(snap Snapshot) string {
	payload, err := json.Marshal(snap)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}
