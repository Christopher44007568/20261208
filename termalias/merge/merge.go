// Package merge owns alias conflict merge/undo semantics.
//
// Invariants:
//   - merging never deletes an original alias or text reference;
//   - undo restores the previous status without losing alias provenance;
//   - homonyms (same surface form bound to different concepts) can never be
//     merged together.
package merge

import (
	"errors"
	"fmt"

	"termalias/term"
)

var (
	ErrGroupNotFound   = errors.New("conflict group not found")
	ErrNotMerged       = errors.New("group is not merged, nothing to undo")
	ErrNoSurfaces      = errors.New("no surfaces selected for merge")
	ErrCanonicalAbsent = errors.New("canonical surface is not present in the group")
)

// HomonymError blocks a merge attempt that spans more than one concept, or
// that conflicts with a known homonym table.
type HomonymError struct {
	Surface  string
	Concepts []string
}

func (e *HomonymError) Error() string {
	return fmt.Sprintf("homonym guard: surface %q is bound to distinct concepts %v, refusing to merge", e.Surface, e.Concepts)
}

// Event is an append-only audit entry. Both merge and undo are recorded so
// every original mapping stays traceable after rollback.
type Event struct {
	Seq       int              `json:"seq"`
	Kind      string           `json:"kind"` // "merge" | "undo"
	GroupID   string           `json:"groupId"`
	Canonical string           `json:"canonical,omitempty"`
	Surfaces  []string         `json:"surfaces,omitempty"`
	Before    term.GroupStatus `json:"before"`
	After     term.GroupStatus `json:"after"`
}

// Service applies merges against an in-memory group set and records events.
type Service struct {
	groups   map[string]*term.ConflictGroup
	homonyms []term.Homonym
	events   []Event
}

func NewService(groups []term.ConflictGroup, homonyms []term.Homonym) *Service {
	s := &Service{
		groups:   map[string]*term.ConflictGroup{},
		homonyms: homonyms,
	}
	for i := range groups {
		s.groups[groups[i].ID] = &groups[i]
	}
	return s
}

func (s *Service) Events() []Event { return append([]Event(nil), s.events...) }

func (s *Service) Group(id string) (*term.ConflictGroup, error) {
	g, ok := s.groups[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrGroupNotFound, id)
	}
	return g, nil
}

// Merge marks a group merged under canonical. All original aliases and their
// affected texts are retained; only status/canonical change.
func (s *Service) Merge(groupID, canonical string, surfaces []string) (Event, error) {
	if len(surfaces) == 0 {
		return Event{}, ErrNoSurfaces
	}
	g, err := s.Group(groupID)
	if err != nil {
		return Event{}, err
	}
	if err := s.guard(g, canonical, surfaces); err != nil {
		return Event{}, err
	}

	before := g.Status
	g.Status = term.StatusMerged
	g.Canonical = canonical
	g.MergeSeq = len(s.events) + 1

	ev := Event{
		Seq:       g.MergeSeq,
		Kind:      "merge",
		GroupID:   groupID,
		Canonical: canonical,
		Surfaces:  append([]string(nil), surfaces...),
		Before:    before,
		After:     term.StatusMerged,
	}
	s.events = append(s.events, ev)
	return ev, nil
}

// Undo reverts a merged group to pending. Alias provenance and affected
// texts are untouched, so no original mapping is ever lost.
func (s *Service) Undo(groupID string) (Event, error) {
	g, err := s.Group(groupID)
	if err != nil {
		return Event{}, err
	}
	if g.Status != term.StatusMerged {
		return Event{}, fmt.Errorf("%w: %s", ErrNotMerged, groupID)
	}
	before := g.Status
	g.Status = term.StatusPending
	g.Canonical = ""

	ev := Event{
		Seq:     len(s.events) + 1,
		Kind:    "undo",
		GroupID: groupID,
		Before:  before,
		After:   term.StatusPending,
	}
	s.events = append(s.events, ev)
	return ev, nil
}

// guard enforces the homonym rule:
//  1. all selected surfaces must exist inside this single concept group;
//  2. the surface must not be registered as a homonym across concepts.
func (s *Service) guard(g *term.ConflictGroup, canonical string, surfaces []string) error {
	available := map[string]struct{}{}
	concepts := map[string]struct{}{}
	for _, a := range g.Aliases {
		available[a.Surface] = struct{}{}
		concepts[a.ConceptID] = struct{}{}
	}
	if len(concepts) > 1 {
		list := keys(concepts)
		return &HomonymError{Surface: canonical, Concepts: list}
	}
	if _, ok := available[canonical]; !ok {
		return fmt.Errorf("%w: %q", ErrCanonicalAbsent, canonical)
	}
	for _, surface := range surfaces {
		if _, ok := available[surface]; !ok {
			return fmt.Errorf("%w: surface %q", ErrCanonicalAbsent, surface)
		}
	}
	for _, h := range s.homonyms {
		if h.Module != g.Module || h.Language != g.Language {
			continue
		}
		for _, surface := range append(append([]string{}, surfaces...), canonical) {
			if term.SameSurface(h.Surface, surface) {
				return &HomonymError{Surface: surface, Concepts: append([]string(nil), h.Concepts...)}
			}
		}
	}
	return nil
}

func keys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
