// Package freeze implements the domain model and storage for the
// component subtree freeze analyzer. It records why an update did not
// propagate into a child subtree: skipped props, skipped context and
// cache boundaries, and keeps fix history per record.
package freeze

import "time"

// Record lifecycle statuses returned to clients.
const (
	StatusCreated      = "created"
	StatusDeduplicated = "deduplicated"
	StatusOpen         = "open"
	StatusRecomputed   = "recomputed"
	StatusFixed        = "fixed"
)

// SkippedProp describes a prop whose change was swallowed by a
// comparison boundary (e.g. shallow-equal memo) so it never reached
// the child component.
type SkippedProp struct {
	Component string `json:"component"`
	Prop      string `json:"prop"`
	Prev      string `json:"prev"`
	Next      string `json:"next"`
	Compare   string `json:"compare"` // e.g. "shallow-equal", "referential-equal"
}

// SkippedContext describes a context propagation that was skipped.
type SkippedContext struct {
	Component string `json:"component"`
	Context   string `json:"context"`
	Reason    string `json:"reason"` // e.g. "selector-opt-out", "stale-subscription"
}

// CacheBoundary describes a memo/cache boundary that blocked the update.
type CacheBoundary struct {
	Component string `json:"component"`
	Kind      string `json:"kind"` // "memo" | "cache" | "computed"
	HitKey    string `json:"hitKey"`
}

// Reason is one diagnosed cause of the freeze. Fixed reasons are kept
// in the record history instead of being deleted.
type Reason struct {
	ID      string     `json:"id"`
	Kind    string     `json:"kind"` // "prop" | "context" | "cache-boundary"
	Detail  string     `json:"detail"`
	Fixed   bool       `json:"fixed"`
	FixedAt *time.Time `json:"fixedAt,omitempty"`
}

// RenderCompare captures render counts before/after a subtree-only
// recompute so users can compare propagation cost.
type RenderCompare struct {
	SubtreeRoot  string         `json:"subtreeRoot"`
	Before       map[string]int `json:"before"`
	After        map[string]int `json:"after"`
	RecomputedAt time.Time      `json:"recomputedAt"`
}

// HistoryEntry preserves an old reason after it was fixed.
type HistoryEntry struct {
	Reason Reason    `json:"reason"`
	Event  string    `json:"event"` // "fixed"
	At     time.Time `json:"at"`
}

// Record is one freeze-analysis result. Within a session, a given
// source maps to exactly one record (deduplicated on re-entry).
type Record struct {
	ID              string           `json:"id"`
	SessionID       string           `json:"sessionId"`
	Seq             int              `json:"seq"` // call order within the session
	Source          string           `json:"source"`
	Status          string           `json:"status"`
	SkippedProps    []SkippedProp    `json:"skippedProps"`
	SkippedContexts []SkippedContext `json:"skippedContexts"`
	CacheBoundaries []CacheBoundary  `json:"cacheBoundaries"`
	Reasons         []Reason         `json:"reasons"`
	Compare         *RenderCompare   `json:"compare,omitempty"`
	History         []HistoryEntry   `json:"history"`
	CreatedAt       time.Time        `json:"createdAt"`
	UpdatedAt       time.Time        `json:"updatedAt"`
}

// Session groups records for one scene. Switching scenes creates a
// new session so probes from different scenes never mix.
type Session struct {
	ID        string    `json:"id"`
	Scene     string    `json:"scene"`
	CreatedAt time.Time `json:"createdAt"`
}
