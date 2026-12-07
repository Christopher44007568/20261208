package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"
)

// Evidence is a single evidence reference attached to an annotation.
type Evidence struct {
	Title string `json:"title"`
	URI   string `json:"uri"`
}

// Annotation is keyed by stable object identity (TargetType + TargetID),
// never by position or endpoint values, so reconnecting an edge or moving
// a node cannot copy annotations from another object.
type Annotation struct {
	ID         string     `json:"id"`
	DatasetID  string     `json:"datasetId"`
	TargetType string     `json:"targetType"` // "node" | "edge"
	TargetID   string     `json:"targetId"`
	Comment    string     `json:"comment"`
	Status     string     `json:"status"` // open | confirmed | disputed
	Evidence   []Evidence `json:"evidence"`
	Orphaned   bool       `json:"orphaned"` // true => lives in the invalid area
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Op is one unit of work inside a task. Ops are replayable.
type Op struct {
	OpID       string      `json:"opId"`
	Type       string      `json:"type"` // upsertAnnotation | deleteObject | restoreObject
	Annotation *Annotation `json:"annotation,omitempty"`
	TargetType string      `json:"targetType,omitempty"`
	TargetID   string      `json:"targetId,omitempty"`
	ForceError string      `json:"forceError,omitempty"` // test hook for the retry path
}

// FailedOp records why an op failed so it can be retried or replayed.
type FailedOp struct {
	Op    Op     `json:"op"`
	Error string `json:"error"`
}

// Task is a batch of annotation ops submitted under a fresh task identity.
type Task struct {
	TaskID     string     `json:"taskId"`
	Identity   string     `json:"identity"`
	DatasetID  string     `json:"datasetId"`
	Ops        []Op       `json:"ops"`
	FailedOps  []FailedOp `json:"failedOps"`
	Status     string     `json:"status"` // done | partial | failed
	Attempts   int        `json:"attempts"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// Identity is a single-use-ish task identity. Issuing a new one expires the
// previous one, so a page that becomes visible again must not reuse a stale
// identity.
type Identity struct {
	Value    string    `json:"value"`
	IssuedAt time.Time `json:"issuedAt"`
	Expired  bool      `json:"expired"`
}

// Store is the in-memory state with JSON file persistence.
type Store struct {
	mu          sync.Mutex
	path        string
	Annotations map[string]*Annotation `json:"annotations"`
	LiveObjects map[string]bool        `json:"liveObjects"` // "node:id" / "edge:id"
	Tasks       map[string]*Task       `json:"tasks"`
	TaskOrder   []string               `json:"taskOrder"`
	Ident       Identity               `json:"identity"`
	Quarantine  []Annotation           `json:"quarantine"` // imported records that failed ownership check
}

func NewStore(path string) *Store {
	s := &Store{
		path:        path,
		Annotations: map[string]*Annotation{},
		LiveObjects: map[string]bool{},
		Tasks:       map[string]*Task{},
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, s)
	}
	return s
}

var ErrStaleIdentity = errors.New("stale_identity")

func (s *Store) saveLocked() {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		_ = os.Rename(tmp, s.path)
	}
}

func objectKey(targetType, targetID string) string {
	return targetType + ":" + targetID
}

// IssueIdentity expires the previous identity and returns a fresh one.
func (s *Store) IssueIdentity() Identity {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Ident.Expired = true
	s.Ident = Identity{
		Value:    fmt.Sprintf("ident-%d", time.Now().UnixNano()),
		IssuedAt: time.Now(),
	}
	s.saveLocked()
	return s.Ident
}

func (s *Store) checkIdentityLocked(identity string) error {
	if identity == "" || identity != s.Ident.Value || s.Ident.Expired {
		return ErrStaleIdentity
	}
	return nil
}

// SyncLiveObjects replaces the set of live objects. Annotations whose target
// is no longer live move to the invalid area (orphaned); annotations whose
// target is live again leave it. Filtering is client-side only and never
// calls this, so filtered-out objects keep their annotations untouched.
func (s *Store) SyncLiveObjects(keys []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.LiveObjects = map[string]bool{}
	for _, k := range keys {
		s.LiveObjects[k] = true
	}
	for _, a := range s.Annotations {
		a.Orphaned = !s.LiveObjects[objectKey(a.TargetType, a.TargetID)]
	}
	s.saveLocked()
}

func (s *Store) applyOpLocked(op Op) error {
	if op.ForceError != "" {
		return fmt.Errorf("forced error: %s", op.ForceError)
	}
	switch op.Type {
	case "upsertAnnotation":
		a := op.Annotation
		if a == nil || a.TargetID == "" || a.TargetType == "" {
			return errors.New("annotation requires targetType and targetId")
		}
		if a.ID == "" {
			a.ID = fmt.Sprintf("ann-%d", time.Now().UnixNano())
		}
		a.Orphaned = !s.LiveObjects[objectKey(a.TargetType, a.TargetID)]
		a.UpdatedAt = time.Now()
		stored := *a
		s.Annotations[a.ID] = &stored
	case "deleteObject":
		delete(s.LiveObjects, objectKey(op.TargetType, op.TargetID))
		for _, a := range s.Annotations {
			if a.TargetType == op.TargetType && a.TargetID == op.TargetID {
				a.Orphaned = true // deleted object: annotations go to invalid area
			}
		}
	case "restoreObject":
		s.LiveObjects[objectKey(op.TargetType, op.TargetID)] = true
		for _, a := range s.Annotations {
			if a.TargetType == op.TargetType && a.TargetID == op.TargetID {
				a.Orphaned = false
			}
		}
	default:
		return fmt.Errorf("unknown op type %q", op.Type)
	}
	return nil
}

// SubmitTask processes a task's ops under a valid identity. Failed ops are
// recorded on the task so they can be retried later; the full task log is
// kept for replay.
func (s *Store) SubmitTask(t *Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkIdentityLocked(t.Identity); err != nil {
		return err
	}
	now := time.Now()
	existing, ok := s.Tasks[t.TaskID]
	if !ok {
		t.CreatedAt = now
		t.Attempts = 0
		t.FailedOps = nil
		s.Tasks[t.TaskID] = t
		s.TaskOrder = append(s.TaskOrder, t.TaskID)
		existing = t
	}
	existing.Attempts++
	existing.UpdatedAt = now
	existing.FailedOps = nil
	for _, op := range t.Ops {
		if err := s.applyOpLocked(op); err != nil {
			existing.FailedOps = append(existing.FailedOps, FailedOp{Op: op, Error: err.Error()})
		}
	}
	switch {
	case len(existing.FailedOps) == 0:
		existing.Status = "done"
	case len(existing.FailedOps) == len(t.Ops):
		existing.Status = "failed"
	default:
		existing.Status = "partial"
	}
	s.saveLocked()
	return nil
}

// RetryTask re-processes only the failed ops of a previous task, under a
// fresh identity. The original task ID is kept so replay stays ordered.
func (s *Store) RetryTask(taskID, identity string) (*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkIdentityLocked(identity); err != nil {
		return nil, err
	}
	t, ok := s.Tasks[taskID]
	if !ok {
		return nil, fmt.Errorf("task %q not found", taskID)
	}
	retry := &Task{TaskID: t.TaskID, Identity: identity, DatasetID: t.DatasetID}
	for _, fo := range t.FailedOps {
		op := fo.Op
		op.ForceError = "" // clear test hook so retry can succeed
		retry.Ops = append(retry.Ops, op)
	}
	s.mu.Unlock()
	err := s.SubmitTask(retry)
	s.mu.Lock()
	return s.Tasks[taskID], err
}

// ListAnnotations returns annotations sorted by ID, orphaned included so the
// client can render the invalid area.
func (s *Store) ListAnnotations() []*Annotation {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Annotation, 0, len(s.Annotations))
	for _, a := range s.Annotations {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ListTasks returns the task log in submission order (for replay/audit).
func (s *Store) ListTasks() []*Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Task, 0, len(s.TaskOrder))
	for _, id := range s.TaskOrder {
		out = append(out, s.Tasks[id])
	}
	return out
}
