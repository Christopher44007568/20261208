package dqrulebench

import (
	"fmt"
	"time"
)

// ServiceName and Version identify the local data-quality rule rehearsal
// service in every generated report and HTTP response.
const (
	ServiceName = "dq-rule-rehearsal-bench"
	Version     = "1.0.0"
)

// Rule operators supported by the rehearsal engine.
const (
	OpRange         = "range"          // numeric closed interval [min,max]; hit when outside
	OpRegexMismatch = "regex_mismatch" // hit when a non-empty value fails the pattern
	OpEmpty         = "empty"          // hit when the field is missing or blank after trimming
	OpLenGt         = "len_gt"         // hit when the rune length is strictly greater than threshold
	OpEq            = "eq"             // hit when the field equals the threshold
	OpDependency    = "dependency"     // derived rule: hit when a declared upstream rule hits
)

// Cell evaluation statuses.
const (
	CellEvaluated = "evaluated" // rule ran to a boolean result
	CellError     = "error"     // evaluation failed with a typed error (no panic)
	CellSkipped   = "skipped"   // precondition missing (empty value, disabled upstream, ...)
	CellDisabled  = "disabled"  // rule is switched off
)

// Review item lifecycle statuses.
const (
	ReviewPending     = "pending"
	ReviewConfirmed   = "confirmed"
	ReviewRejected    = "rejected"
	ReviewInvalidated = "invalidated"
)

// Run lifecycle statuses.
const (
	RunRunning = "running"
	RunDone    = "done"
	RunStale   = "stale"
	RunFailed  = "failed"
)

// Stable machine-readable error codes surfaced by the HTTP service and the
// scenario runner.
const (
	CodeCycleBlocked        = "cycle_blocked"
	CodeStaleTaskIdentity   = "stale_task_identity"
	CodeSourceObjectDeleted = "source_object_deleted"
	CodeNotFound            = "not_found"
	CodeBadRequest          = "bad_request"
	CodeConflict            = "conflict"
)

// Rule is an editable data-quality rule. Rules are persisted separately from
// fixed samples in rules.json.
type Rule struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Enabled     bool           `json:"enabled"`
	Version     int            `json:"version"`
	Operator    string         `json:"operator"`
	Field       string         `json:"field,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
	DependsOn   []string       `json:"dependsOn,omitempty"`
	Description string         `json:"description,omitempty"`
	CreatedAt   string         `json:"createdAt,omitempty"`
	UpdatedAt   string         `json:"updatedAt,omitempty"`
}

// DataObject is the original record under quality inspection.
type DataObject struct {
	ID     string         `json:"id"`
	Fields map[string]any `json:"fields"`
}

// Sample is a fixed rehearsal case. Its Expected map holds explicit
// ruleID -> expected hit values. Expectations are only mutated through
// SetExpected; importing a same-ID sample never overwrites them.
type Sample struct {
	ID            string          `json:"id"`
	Name          string          `json:"name,omitempty"`
	Object        DataObject      `json:"object"`
	Expected      map[string]bool `json:"expected,omitempty"`
	ExpectedError map[string]bool `json:"expectedError,omitempty"`
	CreatedAt     string          `json:"createdAt,omitempty"`
}

// Cell is one rule x sample evaluation result in the latest cache.
type Cell struct {
	RuleID      string `json:"ruleId"`
	RuleVersion int    `json:"ruleVersion"`
	SampleID    string `json:"sampleId"`
	ObjectID    string `json:"objectId"`
	Hit         bool   `json:"hit"`
	Status      string `json:"status"`
	Detail      string `json:"detail"`
	Error       string `json:"error,omitempty"`

	ExpectedHit *bool `json:"expectedHit,omitempty"`
	ExpectedErr bool  `json:"expectedError,omitempty"`
	Match       *bool `json:"match,omitempty"`
	Conflict    bool  `json:"conflict,omitempty"`
}

// Evidence is an append-only failure record frozen at the rule version that
// produced it. Editing (fixing) a rule bumps its version; old evidence stays.
type Evidence struct {
	ID           string `json:"id"`
	RunID        string `json:"runId"`
	RuleID       string `json:"ruleId"`
	RuleVersion  int    `json:"ruleVersion"`
	SampleID     string `json:"sampleId"`
	ObjectID     string `json:"objectId"`
	RuleSnapshot Rule   `json:"ruleSnapshot"`
	Hit          bool   `json:"hit"`
	Detail       string `json:"detail"`
	CreatedAt    string `json:"createdAt"`
}

// ReviewItem is a pending-confirmation entry produced from a hit.
type ReviewItem struct {
	ID          string `json:"id"`
	RunID       string `json:"runId"`
	EvidenceID  string `json:"evidenceId"`
	RuleID      string `json:"ruleId"`
	RuleVersion int    `json:"ruleVersion"`
	SampleID    string `json:"sampleId"`
	ObjectID    string `json:"objectId"`
	Hit         bool   `json:"hit"`
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

// Run is one rehearsal execution identity. Generation fencing invalidates
// old run identities after a checkpoint restore.
type Run struct {
	ID         string   `json:"id"`
	Gen        int      `json:"gen"`
	Status     string   `json:"status"`
	Full       bool     `json:"full"`
	Rules      []string `json:"rules,omitempty"`
	Cells      int      `json:"cells"`
	CreatedAt  string   `json:"createdAt"`
	FinishedAt string   `json:"finishedAt,omitempty"`
}

// Checkpoint is a restorable history point capturing rules, samples and the
// run-fence generation.
type Checkpoint struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Gen       int      `json:"gen"`
	CreatedAt string   `json:"createdAt"`
	Rules     []Rule   `json:"rules"`
	Samples   []Sample `json:"samples"`
}

// APIError carries a stable code, HTTP status and optional details.
type APIError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	HTTP    int            `json:"-"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s: %s", e.Code, e.Message)
	}
	return e.Code
}

func newAPIError(code string, http int, message string) *APIError {
	return &APIError{Code: code, HTTP: http, Message: message}
}

// Clock is injectable for deterministic scenarios.
type Clock interface{ Now() time.Time }

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }
