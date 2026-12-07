package outline

import (
	"errors"
	"fmt"
	"sync"
)

// Store holds the multi-file outline. All mutations are serialized through a
// single mutex so responses are produced in request order, each stamped with
// a monotonically increasing version and sequence number.
type Store struct {
	mu      sync.Mutex
	files   []*File
	version int
	seq     int
	log     []ChangeLogEntry
	undo    []snapshot
}

type snapshot struct {
	files   []*File
	version int
}

func NewStore(files []*File) *Store {
	s := &Store{files: files, version: 1}
	s.reindexLocked()
	return s
}

// State is a versioned snapshot of the whole outline for clients.
type State struct {
	Version int     `json:"version"`
	Files   []*File `json:"files"`
}

func (s *Store) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return State{Version: s.version, Files: cloneFiles(s.files)}
}

// ChangesSince returns the committed log entries after the given version,
// used as server-side evidence when a backgrounded page detects a conflict.
func (s *Store) ChangesSince(version int) (int, []ChangeLogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ChangeLogEntry
	for _, e := range s.log {
		if e.Version > version {
			out = append(out, e)
		}
	}
	return s.version, out
}

// Apply validates and commits a move atomically: any failure restores the
// pre-move snapshot so no half-moved structure is left behind. Only
// references related to the moved subtree are recomputed.
func (s *Store) Apply(op MoveOp, collapsed map[string]bool) (ChangeLogEntry, []LinkChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snap := snapshot{files: cloneFiles(s.files), version: s.version}

	affected, err := s.moveLocked(op, collapsed)
	if err != nil {
		s.files = snap.files
		s.reindexLocked()
		return ChangeLogEntry{}, nil, err
	}

	s.undo = append(s.undo, snap)
	s.version++
	s.seq++
	entry := ChangeLogEntry{Version: s.version, Seq: s.seq, Kind: "move", Op: op, Affected: affected}
	s.log = append(s.log, entry)
	return entry, affected, nil
}

// Undo restores the hierarchy, order and original links from the most recent
// committed snapshot.
func (s *Store) Undo() (ChangeLogEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.undo) == 0 {
		return ChangeLogEntry{}, errors.New("nothing to undo")
	}
	snap := s.undo[len(s.undo)-1]
	s.undo = s.undo[:len(s.undo)-1]
	s.files = snap.files
	s.reindexLocked()

	s.version++
	s.seq++
	entry := ChangeLogEntry{Version: s.version, Seq: s.seq, Kind: "undo"}
	s.log = append(s.log, entry)
	return entry, nil
}

// Preview computes the affected internal links for a move without committing.
// Targets inside collapsed chapters are included in the computation.
func (s *Store) Preview(op MoveOp, collapsed map[string]bool) (int, []LinkChange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snap := cloneFiles(s.files)
	affected, err := s.moveLocked(op, collapsed)
	s.files = snap
	s.reindexLocked()
	if err != nil {
		return s.version, nil, err
	}
	return s.version, affected, nil
}

func (s *Store) findFileLocked(id string) *File {
	for _, f := range s.files {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (s *Store) findNodeLocked(id string) (file *File, parent *Node, idx int, n *Node) {
	for _, f := range s.files {
		if p, i, node := findIn(f.Root, id); node != nil {
			return f, p, i, node
		}
	}
	return nil, nil, -1, nil
}

func findIn(list []*Node, id string) (*Node, int, *Node) {
	for i, n := range list {
		if n.ID == id {
			return nil, i, n
		}
		if p, idx, found := findInParent(n, id); found != nil {
			return p, idx, found
		}
	}
	return nil, -1, nil
}

// findInParent searches the subtree of parent for id, returning the
// immediate parent of the match.
func findInParent(parent *Node, id string) (*Node, int, *Node) {
	for i, c := range parent.Children {
		if c.ID == id {
			return parent, i, c
		}
		if p, idx, found := findInParent(c, id); found != nil {
			return p, idx, found
		}
	}
	return nil, -1, nil
}

var ErrInvalidMove = errors.New("invalid move")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidMove, fmt.Sprintf(format, args...))
}
