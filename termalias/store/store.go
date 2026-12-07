// Package store persists the local alias-conflict state as JSON snapshots and
// keeps a checkpoint history so older checkpoints can be compared against
// later commits before any rollback.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"termalias/term"
)

// State is the full persisted working state.
type State struct {
	Version   int                  `json:"version"`
	Concepts  []term.Concept       `json:"concepts"`
	Groups    []term.ConflictGroup `json:"groups"`
	Homonyms  []term.Homonym       `json:"homonyms"`
	UpdatedAt string               `json:"updatedAt"`
}

// Checkpoint is one immutable historical commit of the state.
type Checkpoint struct {
	Seq       int    `json:"seq"`
	Label     string `json:"label"`
	CreatedAt string `json:"createdAt"`
	State     State  `json:"state"`
}

// Store holds the live state plus append-only checkpoints on disk.
type Store struct {
	dir string
}

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir}, nil
}

func (s *Store) statePath() string   { return filepath.Join(s.dir, "state.json") }
func (s *Store) historyPath() string { return filepath.Join(s.dir, "checkpoints.json") }

// Group returns the conflict group with the given ID. A missing group has
// the explicit status "absent" so callers never mistake zero values for data.
func (st State) Group(id string) term.ConflictGroup {
	for _, g := range st.Groups {
		if g.ID == id {
			return g
		}
	}
	return term.ConflictGroup{Status: "absent"}
}

// Load reads the current state. A missing file yields an empty state.
func (s *Store) Load() (State, error) {
	data, err := os.ReadFile(s.statePath())
	if os.IsNotExist(err) {
		return State{Version: 0}, nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}, err
	}
	return st, nil
}

// Save writes state and bumps its version (the "commit sequence"). Every
// successful save is one later commit relative to existing checkpoints.
func (s *Store) Save(st State, at string) (State, error) {
	prev, err := s.Load()
	if err != nil {
		return State{}, err
	}
	st.Version = prev.Version + 1
	st.UpdatedAt = at
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return State{}, err
	}
	if err := os.WriteFile(s.statePath(), data, 0o644); err != nil {
		return State{}, err
	}
	return st, nil
}

// Checkpoint stores an immutable snapshot labeled for later rollback.
func (s *Store) Checkpoint(label, at string) (Checkpoint, error) {
	st, err := s.Load()
	if err != nil {
		return Checkpoint{}, err
	}
	history, err := s.History()
	if err != nil {
		return Checkpoint{}, err
	}
	cp := Checkpoint{
		Seq:       len(history) + 1,
		Label:     label,
		CreatedAt: at,
		State:     cloneState(st),
	}
	history = append(history, cp)
	if err := writeJSON(s.historyPath(), history); err != nil {
		return Checkpoint{}, err
	}
	return cp, nil
}

// History returns all checkpoints oldest-first.
func (s *Store) History() ([]Checkpoint, error) {
	data, err := os.ReadFile(s.historyPath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var history []Checkpoint
	if err := json.Unmarshal(data, &history); err != nil {
		return nil, err
	}
	return history, nil
}

// LatestCheckpoint returns the most recent checkpoint, if any.
func (s *Store) LatestCheckpoint() (*Checkpoint, error) {
	history, err := s.History()
	if err != nil || len(history) == 0 {
		return nil, err
	}
	return &history[len(history)-1], nil
}

// FindCheckpoint locates a checkpoint by label or sequence number.
func (s *Store) FindCheckpoint(ref string) (*Checkpoint, error) {
	history, err := s.History()
	if err != nil {
		return nil, err
	}
	for i := range history {
		cp := &history[i]
		if cp.Label == ref || fmt.Sprintf("%d", cp.Seq) == ref {
			return cp, nil
		}
	}
	return nil, fmt.Errorf("checkpoint %q not found", ref)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func cloneState(st State) State {
	data, _ := json.Marshal(st)
	var out State
	_ = json.Unmarshal(data, &out)
	return out
}

// SortedGroupIDs is a small helper for stable diff output.
func SortedGroupIDs(st State) []string {
	ids := make([]string, 0, len(st.Groups))
	for _, g := range st.Groups {
		ids = append(ids, g.ID)
	}
	sort.Strings(ids)
	return ids
}
