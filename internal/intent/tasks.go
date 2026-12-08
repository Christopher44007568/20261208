package intent

import (
	"strconv"
	"sync"
	"time"
)

// TaskStatus is the lifecycle of a download task.
type TaskStatus string

const (
	TaskCreated   TaskStatus = "created"
	TaskStreaming TaskStatus = "downloading"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
	TaskCanceled  TaskStatus = "canceled"
)

// DownloadTask is the single server-side download job produced by a
// successful confirmation. One intent can ever produce at most one task.
type DownloadTask struct {
	ID             string     `json:"id"`
	IntentID       string     `json:"intentId"`
	SessionID      string     `json:"sessionId"`
	LinkID         string     `json:"linkId"`
	Fingerprint    string     `json:"fingerprint"`
	Attrs          Snapshot   `json:"attrs"`
	TempTokenID    string     `json:"tempTokenId"`
	TempURL        string     `json:"tempUrl,omitempty"`
	DownloadPath   string     `json:"downloadPath"`
	Status         TaskStatus `json:"status"`
	IdempotencyKey string     `json:"idempotencyKey,omitempty"`
	Deduped        bool       `json:"deduped,omitempty"`
	ErrorCode      string     `json:"errorCode,omitempty"`
	ErrorReason    string     `json:"errorReason,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// TaskManager enforces exactly-one-task per confirmed intent and supports
// idempotent retries keyed by the client idempotency key.
type TaskManager struct {
	mu       sync.Mutex
	tasks    map[string]*DownloadTask
	byIntent map[string]string
	byIdem   map[string]string
	seq      int64
	now      func() time.Time
}

func NewTaskManager() *TaskManager {
	return &TaskManager{
		tasks:    make(map[string]*DownloadTask),
		byIntent: make(map[string]string),
		byIdem:   make(map[string]string),
		now:      time.Now,
	}
}

// Start creates the task for an intent or returns the existing one. The
// boolean result is true when the returned task was reused (duplicate
// click / retry / concurrent confirmation).
func (m *TaskManager) Start(intent *Intent, idempotencyKey string) (*DownloadTask, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if idempotencyKey != "" {
		if taskID, ok := m.byIdem[idempotencyKey]; ok {
			task := m.tasks[taskID]
			clone := task.clone()
			clone.Deduped = true
			return clone, true
		}
	}
	if taskID, ok := m.byIntent[intent.ID]; ok {
		task := m.tasks[taskID]
		clone := task.clone()
		clone.Deduped = true
		return clone, true
	}

	now := m.now()
	m.seq++
	taskID := "task-" + strconv.FormatInt(m.seq, 10)
	task := &DownloadTask{
		ID:             taskID,
		IntentID:       intent.ID,
		SessionID:      intent.SessionID,
		LinkID:         intent.LinkID,
		Fingerprint:    intent.Current().Fingerprint,
		Attrs:          intent.Current().Snapshot,
		TempTokenID:    intent.TempTokenID,
		TempURL:        intent.TempURL,
		DownloadPath:   "/api/tasks/" + taskID + "/download",
		Status:         TaskCreated,
		IdempotencyKey: idempotencyKey,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	m.tasks[task.ID] = task
	m.byIntent[intent.ID] = task.ID
	if idempotencyKey != "" {
		m.byIdem[idempotencyKey] = task.ID
	}
	return task.clone(), false
}

// Get returns a task copy.
func (m *TaskManager) Get(id string) (*DownloadTask, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.tasks[id]
	if !ok {
		return nil, false
	}
	return task.clone(), true
}

// ListSession returns tasks for a session, newest first.
func (m *TaskManager) ListSession(sessionID string) []*DownloadTask {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []*DownloadTask
	for _, task := range m.tasks {
		if task.SessionID == sessionID {
			out = append(out, task.clone())
		}
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].CreatedAt.After(out[i].CreatedAt) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// UpdateStatus applies a lifecycle transition and records an optional error.
func (m *TaskManager) UpdateStatus(id string, status TaskStatus, code, reason string) (*DownloadTask, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task, ok := m.tasks[id]
	if !ok {
		return nil, false
	}
	task.Status = status
	task.UpdatedAt = m.now()
	if code != "" {
		task.ErrorCode = code
		task.ErrorReason = reason
	}
	return task.clone(), true
}

func (t *DownloadTask) clone() *DownloadTask {
	clone := *t
	clone.Attrs.SourceChain = append([]SourceHop(nil), t.Attrs.SourceChain...)
	return &clone
}
