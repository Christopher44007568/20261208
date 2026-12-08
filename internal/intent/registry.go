package intent

import (
	"sort"
	"strconv"
	"sync"
	"time"
)

// IntentState is the lifecycle state of a confirmation aggregate.
type IntentState string

const (
	StateAwaiting   IntentState = "awaiting_confirmation"
	StateConfirming IntentState = "confirming"
	StateConfirmed  IntentState = "confirmed"
	StateCanceled   IntentState = "canceled"
	StateConflict   IntentState = "conflict"
)

// IntentVersion is one observed source version of an intent.
type IntentVersion struct {
	Revision    int64     `json:"revision"`
	Snapshot    Snapshot  `json:"snapshot"`
	Fingerprint string    `json:"fingerprint"`
	Source      string    `json:"source"`
	RecordedAt  time.Time `json:"recordedAt"`
}

// Intent is the versioned download-link confirmation aggregate.
type Intent struct {
	ID          string          `json:"id"`
	SessionID   string          `json:"sessionId"`
	LinkID      string          `json:"linkId"`
	State       IntentState     `json:"state"`
	Revision    int64           `json:"revision"`
	Versions    []IntentVersion `json:"versions"`
	TempTokenID string          `json:"tempTokenId,omitempty"`
	TempURL     string          `json:"tempUrl,omitempty"`
	TaskID      string          `json:"taskId,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

// Current returns the latest version.
func (i *Intent) Current() IntentVersion {
	return i.Versions[len(i.Versions)-1]
}

// Registry stores intents and enforces optimistic revision checks. There is
// at most one open intent per (session, link); repeated clicks and filter
// changes resume the same aggregate instead of spawning duplicates.
type Registry struct {
	mu      sync.Mutex
	intents map[string]*Intent
	open    map[string]string
	seq     int64
	now     func() time.Time
}

func NewRegistry() *Registry {
	return &Registry{
		intents: make(map[string]*Intent),
		open:    make(map[string]string),
		now:     time.Now,
	}
}

func openKey(sessionID, linkID string) string {
	return sessionID + "\x00" + linkID
}

// Get returns a defensive copy of an intent.
func (r *Registry) Get(id string) (*Intent, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	intent, ok := r.intents[id]
	if !ok {
		return nil, false
	}
	return intent.cloneLocked(), true
}

// OpenFor returns the active (non-terminal) intent for a session+link.
func (r *Registry) OpenFor(sessionID, linkID string) (*Intent, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.open[openKey(sessionID, linkID)]
	if !ok {
		return nil, false
	}
	intent := r.intents[id]
	if intent == nil || intent.State == StateCanceled || intent.State == StateConfirmed {
		return nil, false
	}
	return intent.cloneLocked(), true
}

// CreateOpen creates a new intent at revision 1. If an open intent already
// exists for the session+link it is returned unchanged, making prepare
// idempotent under repeated clicks.
func (r *Registry) CreateOpen(sessionID, linkID, tempTokenID, tempURL string, snap Snapshot, source string) (*Intent, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := openKey(sessionID, linkID)
	if existingID, ok := r.open[key]; ok {
		if existing := r.intents[existingID]; existing != nil &&
			existing.State != StateCanceled && existing.State != StateConfirmed {
			return existing.cloneLocked(), false
		}
		delete(r.open, key)
	}
	now := r.now()
	r.seq++
	intent := &Intent{
		ID:          "int-" + strconv.FormatInt(r.seq, 10),
		SessionID:   sessionID,
		LinkID:      linkID,
		State:       StateAwaiting,
		Revision:    1,
		TempTokenID: tempTokenID,
		TempURL:     tempURL,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	intent.Versions = []IntentVersion{{
		Revision:    1,
		Snapshot:    snap,
		Fingerprint: snap.Fingerprint(),
		Source:      source,
		RecordedAt:  now,
	}}
	r.intents[intent.ID] = intent
	r.open[key] = intent.ID
	return intent.cloneLocked(), true
}

// Advance appends a new source version and bumps the revision. It is used by
// explicit refresh after source change and by the deterministic concurrent
// update simulation.
func (r *Registry) Advance(id, tempTokenID, tempURL string, snap Snapshot, source string) (*Intent, *AppError) {
	r.mu.Lock()
	defer r.mu.Unlock()
	intent, ok := r.intents[id]
	if !ok {
		return nil, NewError(CodeNotFound, "下载意图不存在", "意图 ID 无效或已过期", 404)
	}
	if intent.State == StateCanceled || intent.State == StateConfirmed {
		return nil, NewError(CodeInvalidState, "意图已结束", "已取消或已确认的意图不能再更新来源版本", 409)
	}
	intent.Revision++
	now := r.now()
	intent.Versions = append(intent.Versions, IntentVersion{
		Revision:    intent.Revision,
		Snapshot:    snap,
		Fingerprint: snap.Fingerprint(),
		Source:      source,
		RecordedAt:  now,
	})
	if tempTokenID != "" {
		intent.TempTokenID = tempTokenID
	}
	if tempURL != "" {
		intent.TempURL = tempURL
	}
	intent.State = StateAwaiting
	intent.UpdatedAt = now
	return intent.cloneLocked(), nil
}

// CheckRevision verifies the caller's base revision against the current one.
// A mismatch yields a RevisionConflict describing both versions; the HTTP
// layer must surface it instead of selecting a version silently.
func (r *Registry) CheckRevision(id string, baseRevision int64) (*Intent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	intent, ok := r.intents[id]
	if !ok {
		return nil, NewError(CodeNotFound, "下载意图不存在", "意图 ID 无效或已过期", 404)
	}
	if baseRevision == intent.Revision {
		return intent.cloneLocked(), nil
	}
	var yourFP string
	for _, version := range intent.Versions {
		if version.Revision == baseRevision {
			yourFP = version.Fingerprint
			break
		}
	}
	current := intent.Current()
	conflict := &RevisionConflict{
		YourRevision:       baseRevision,
		CurrentRevision:    intent.Revision,
		YourFingerprint:    yourFP,
		CurrentFingerprint: current.Fingerprint,
		CurrentSnapshot:    &current.Snapshot,
		Message:            "concurrent source version detected",
	}
	return intent.cloneLocked(), conflict
}

// MarkState transitions state and optionally binds a task id.
func (r *Registry) MarkState(id string, state IntentState, taskID string) (*Intent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	intent, ok := r.intents[id]
	if !ok {
		return nil, NewError(CodeNotFound, "下载意图不存在", "意图 ID 无效或已过期", 404)
	}
	intent.State = state
	if taskID != "" {
		intent.TaskID = taskID
	}
	intent.UpdatedAt = r.now()
	if state == StateCanceled || state == StateConfirmed {
		delete(r.open, openKey(intent.SessionID, intent.LinkID))
	}
	return intent.cloneLocked(), nil
}

// ListSession returns intents for a session, newest first.
func (r *Registry) ListSession(sessionID string) []*Intent {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*Intent
	for _, intent := range r.intents {
		if intent.SessionID == sessionID {
			out = append(out, intent.cloneLocked())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (i *Intent) cloneLocked() *Intent {
	clone := *i
	clone.Versions = append([]IntentVersion(nil), i.Versions...)
	for idx := range clone.Versions {
		chain := i.Versions[idx].Snapshot.SourceChain
		clone.Versions[idx].Snapshot.SourceChain = append([]SourceHop(nil), chain...)
	}
	return &clone
}
