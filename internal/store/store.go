package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrNotFound     = errors.New("not found")
)

type Target struct {
	EntityID  string `json:"entityId"`
	ColumnKey string `json:"columnKey"`
	Label     string `json:"label,omitempty"`
}

type Note struct {
	ID        string    `json:"id"`
	Left      string    `json:"left"`
	Right     string    `json:"right"`
	EntityID  string    `json:"entityId"`
	ColumnKey string    `json:"columnKey"`
	Text      string    `json:"text"`
	Kind      string    `json:"kind"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"createdAt"`
}

type BatchRequest struct {
	Left           string   `json:"left"`
	Right          string   `json:"right"`
	Targets        []Target `json:"targets"`
	Text           string   `json:"text"`
	Kind           string   `json:"kind"`
	Author         string   `json:"author"`
	IdempotencyKey string   `json:"idempotencyKey"`
}

type ScopeSummary struct {
	Left  string `json:"left"`
	Right string `json:"right"`
	Count int    `json:"count"`
}

type BatchResult struct {
	Created      []Note         `json:"created"`
	Scope        ScopeSummary   `json:"scope"`
	OtherScopes  []ScopeSummary `json:"otherScopes"`
	Deduplicated bool           `json:"deduplicated"`
}

type AutoLayout struct {
	Left      string          `json:"left"`
	Right     string          `json:"right"`
	State     json.RawMessage `json:"state"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type SavedView struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Left      string          `json:"left"`
	Right     string          `json:"right"`
	State     json.RawMessage `json:"state"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type idemRecord struct {
	scope     string
	notes     []Note
	createdAt time.Time
}

type Store struct {
	mu sync.RWMutex

	seq     int64
	notes   []Note
	noteSeq int64
	idem    map[string]idemRecord
	layouts map[string]AutoLayout
	views   map[string]SavedView
	viewSeq int64
}

func New() *Store {
	return &Store{
		idem:    make(map[string]idemRecord),
		layouts: make(map[string]AutoLayout),
		views:   make(map[string]SavedView),
	}
}

func scopeKey(left, right string) string {
	return left + "\x1f" + right
}

func validateScope(left, right string) error {
	if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
		return fmt.Errorf("%w: both versions are required", ErrInvalidInput)
	}
	if left == right {
		return fmt.Errorf("%w: versions must differ", ErrInvalidInput)
	}
	return nil
}

// AddNotes is append-only. Notes are scoped by the version pair, so a batch
// write for v1→v2 can never replace notes stored under v2→v3.
func (s *Store) AddNotes(req BatchRequest) (BatchResult, error) {
	if err := validateScope(req.Left, req.Right); err != nil {
		return BatchResult{}, err
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return BatchResult{}, fmt.Errorf("%w: note text is required", ErrInvalidInput)
	}
	if len(text) > 4000 {
		return BatchResult{}, fmt.Errorf("%w: note is too long", ErrInvalidInput)
	}
	if len(req.Targets) == 0 || len(req.Targets) > 500 {
		return BatchResult{}, fmt.Errorf("%w: target count must be 1..500", ErrInvalidInput)
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = "note"
	}
	author := strings.TrimSpace(req.Author)
	if author == "" {
		author = "本机用户"
	}

	// Collapse repeated targets in one batch instead of creating duplicates.
	unique := make([]Target, 0, len(req.Targets))
	seen := map[string]bool{}
	for _, target := range req.Targets {
		if strings.TrimSpace(target.EntityID) == "" {
			return BatchResult{}, fmt.Errorf("%w: entity id is required", ErrInvalidInput)
		}
		column := strings.TrimSpace(target.ColumnKey)
		if column == "" {
			column = "__row"
		}
		key := target.EntityID + "\x1f" + column
		if seen[key] {
			continue
		}
		seen[key] = true
		target.EntityID = strings.TrimSpace(target.EntityID)
		target.ColumnKey = column
		unique = append(unique, target)
	}

	scope := scopeKey(req.Left, req.Right)
	idemKey := ""
	if strings.TrimSpace(req.IdempotencyKey) != "" {
		idemKey = scope + "\x1f" + strings.TrimSpace(req.IdempotencyKey)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if idemKey != "" {
		if prior, ok := s.idem[idemKey]; ok {
			return BatchResult{
				Created:      cloneNotes(prior.notes),
				Scope:        ScopeSummary{Left: req.Left, Right: req.Right, Count: s.scopeCountLocked(scope)},
				OtherScopes:  s.otherScopeSummariesLocked(scope),
				Deduplicated: true,
			}, nil
		}
	}

	now := time.Now().UTC()
	created := make([]Note, 0, len(unique))
	for _, target := range unique {
		s.noteSeq++
		note := Note{
			ID:        fmt.Sprintf("note-%d-%d", now.UnixMilli(), s.noteSeq),
			Left:      req.Left,
			Right:     req.Right,
			EntityID:  target.EntityID,
			ColumnKey: target.ColumnKey,
			Text:      text,
			Kind:      kind,
			Author:    author,
			CreatedAt: now,
		}
		s.notes = append(s.notes, note)
		created = append(created, note)
	}
	if idemKey != "" {
		s.idem[idemKey] = idemRecord{scope: scope, notes: cloneNotes(created), createdAt: now}
	}
	return BatchResult{
		Created:     cloneNotes(created),
		Scope:       ScopeSummary{Left: req.Left, Right: req.Right, Count: s.scopeCountLocked(scope)},
		OtherScopes: s.otherScopeSummariesLocked(scope),
	}, nil
}

func (s *Store) Notes(left, right string) ([]Note, error) {
	if err := validateScope(left, right); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Note, 0)
	for _, note := range s.notes {
		if note.Left == left && note.Right == right {
			out = append(out, note)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (s *Store) AllNotes() []Note {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneNotes(s.notes)
}

func (s *Store) NotesByScope() []ScopeSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.allScopesLocked()
}

func (s *Store) DeleteNote(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.notes {
		if s.notes[i].ID == id {
			s.notes = append(s.notes[:i], s.notes[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func (s *Store) PutLayout(left, right string, state json.RawMessage) (AutoLayout, error) {
	if err := validateScope(left, right); err != nil {
		return AutoLayout{}, err
	}
	if err := validateState(state); err != nil {
		return AutoLayout{}, err
	}
	now := time.Now().UTC()
	layout := AutoLayout{Left: left, Right: right, State: cloneRaw(state), UpdatedAt: now}
	s.mu.Lock()
	s.layouts[scopeKey(left, right)] = layout
	s.mu.Unlock()
	return layout, nil
}

func (s *Store) Layout(left, right string) (AutoLayout, bool, error) {
	if err := validateScope(left, right); err != nil {
		return AutoLayout{}, false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	layout, ok := s.layouts[scopeKey(left, right)]
	if !ok {
		return AutoLayout{}, false, nil
	}
	layout.State = cloneRaw(layout.State)
	return layout, true, nil
}

func (s *Store) CreateView(name, left, right string, state json.RawMessage) (SavedView, error) {
	if err := validateScope(left, right); err != nil {
		return SavedView{}, err
	}
	clean := strings.TrimSpace(name)
	if clean == "" || len(clean) > 80 {
		return SavedView{}, fmt.Errorf("%w: view name must be 1..80 characters", ErrInvalidInput)
	}
	if err := validateState(state); err != nil {
		return SavedView{}, err
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.viewSeq++
	view := SavedView{
		ID:   fmt.Sprintf("view-%d-%d", now.UnixMilli(), s.viewSeq),
		Name: clean, Left: left, Right: right, State: cloneRaw(state),
		CreatedAt: now, UpdatedAt: now,
	}
	s.views[view.ID] = view
	return view, nil
}

func (s *Store) Views() []SavedView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SavedView, 0, len(s.views))
	for _, view := range s.views {
		view.State = cloneRaw(view.State)
		out = append(out, view)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

func (s *Store) DeleteView(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.views[id]; !ok {
		return ErrNotFound
	}
	delete(s.views, id)
	return nil
}

func (s *Store) scopeCountLocked(scope string) int {
	count := 0
	for _, note := range s.notes {
		if scopeKey(note.Left, note.Right) == scope {
			count++
		}
	}
	return count
}

func (s *Store) otherScopeSummariesLocked(scope string) []ScopeSummary {
	all := s.allScopesLocked()
	out := make([]ScopeSummary, 0, len(all))
	for _, summary := range all {
		if scopeKey(summary.Left, summary.Right) != scope {
			out = append(out, summary)
		}
	}
	return out
}

func (s *Store) allScopesLocked() []ScopeSummary {
	counts := map[string]int{}
	for _, note := range s.notes {
		counts[scopeKey(note.Left, note.Right)]++
	}
	out := make([]ScopeSummary, 0, len(counts))
	for key, count := range counts {
		parts := strings.SplitN(key, "\x1f", 2)
		if len(parts) == 2 {
			out = append(out, ScopeSummary{Left: parts[0], Right: parts[1], Count: count})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Left == out[j].Left {
			return out[i].Right < out[j].Right
		}
		return out[i].Left < out[j].Left
	})
	return out
}

func validateState(state json.RawMessage) error {
	if len(state) == 0 {
		return fmt.Errorf("%w: layout state is required", ErrInvalidInput)
	}
	if len(state) > 256*1024 {
		return fmt.Errorf("%w: layout state is too large", ErrInvalidInput)
	}
	var probe map[string]any
	if err := json.Unmarshal(state, &probe); err != nil {
		return fmt.Errorf("%w: layout state must be a JSON object", ErrInvalidInput)
	}
	return nil
}

func cloneNotes(in []Note) []Note {
	out := make([]Note, len(in))
	copy(out, in)
	return out
}

func cloneRaw(in json.RawMessage) json.RawMessage {
	out := make(json.RawMessage, len(in))
	copy(out, in)
	return out
}
