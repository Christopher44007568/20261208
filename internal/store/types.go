// Package store holds the append-only application state: imported events,
// immutable policy versions and immutable replay runs.
package store

import "cspreplay/internal/model"

// PolicyVersion is an immutable snapshot of a CSP policy text. Every edit
// creates a new revision; old versions are never mutated or deleted.
type PolicyVersion struct {
	ID        string `json:"id"`
	Revision  int    `json:"revision"`
	Text      string `json:"text"`
	Hash      string `json:"hash"`
	Note      string `json:"note,omitempty"`
	Source    string `json:"source"` // seed | user | reset
	CreatedAt string `json:"createdAt"`
}

// Scope describes which events a replay run covered.
type Scope struct {
	Kind      string   `json:"kind"`                // all | affected | events | group
	Dimension string   `json:"dimension,omitempty"` // page | resource | directive
	Key       string   `json:"key,omitempty"`
	EventIDs  []string `json:"eventIds,omitempty"`
}

// Verdict is one event's replay result under one specific policy version.
type Verdict struct {
	EventID            string `json:"eventId"`
	PolicyID           string `json:"policyId"`
	PolicyRevision     int    `json:"policyRevision"`
	Decision           string `json:"decision"` // allowed | blocked | indeterminate | error
	Allowed            bool   `json:"allowed"`
	GoverningDirective string `json:"governingDirective"`
	MatchedSource      string `json:"matchedSource,omitempty"`
	Reason             string `json:"reason"`
	ResolvedURI        string `json:"resolvedUri,omitempty"`
	ChangedDirective   string `json:"changedDirective,omitempty"` // why this event was in scope
	StepMS             int64  `json:"stepMs,omitempty"`
	CheckedAt          string `json:"checkedAt"`
	TestEndpointVer    string `json:"testEndpointVersion,omitempty"`
}

// Run is an immutable replay execution record. Runs are only appended; a
// canceled/failed run is retained with its terminal status and partial results.
type Run struct {
	ID                   string     `json:"id"`
	Seq                  int        `json:"seq"`
	Trigger              string     `json:"trigger"` // seed | import | policy-change | manual | group
	Status               string     `json:"status"`  // running | completed | failed | canceled
	CreatedAt            string     `json:"createdAt"`
	StartedAt            string     `json:"startedAt"`
	FinishedAt           string     `json:"finishedAt,omitempty"`
	PolicyID             string     `json:"policyId"`
	PolicyRevision       int        `json:"policyRevision"`
	Scope                Scope      `json:"scope"`
	ChangedDirectives    []string   `json:"changedDirectives,omitempty"`
	Results              []*Verdict `json:"results"`
	TestEndpointVersion  string     `json:"testEndpointVersion,omitempty"`
	StepDelayMS          int        `json:"stepDelayMs,omitempty"`
	Error                string     `json:"error,omitempty"`
	Canceled             bool       `json:"canceled,omitempty"`
	IgnoredLateResponses int        `json:"ignoredLateResponses,omitempty"`
}

// Data is the persisted root document.
type Data struct {
	SchemaVersion    int                  `json:"schemaVersion"`
	Events           []*model.Event       `json:"events"`
	Batches          []*model.ImportBatch `json:"batches"`
	Policies         []*PolicyVersion     `json:"policies"`
	CurrentPolicyID  string               `json:"currentPolicyId"`
	CapturedPolicies map[string]string    `json:"capturedPolicies,omitempty"`
	Runs             []*Run               `json:"runs"`
	RunSeq           int                  `json:"runSeq"`
	BatchSeq         int                  `json:"batchSeq"`
	PolicySeq        int                  `json:"policySeq"`
}
