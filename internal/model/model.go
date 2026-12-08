// Package model defines the bilingual sync editor's domain types.
//
// The central identity concept is the stable concept ID (CID): a bilingual
// paragraph pair keeps the same CID across text edits, splits and merges.
// Structural operations are recorded as lineage events so change detection
// is identity based and never compares whole documents positionally.
package model

// Source describes where a sync request originated. It is recorded on every
// sync run and on the request-access log so verification can prove the
// provenance of each bilingual sync call.
type Source struct {
	App       string `json:"app"`
	ClientID  string `json:"clientId"`
	SessionID string `json:"sessionId"`
	User      string `json:"user"`
	Entry     string `json:"entry"`
	Trigger   string `json:"trigger"`
	Note      string `json:"note,omitempty"`
}

// Concept is one stable bilingual content unit (a paired paragraph).
type Concept struct {
	CID        string   `json:"cid"`
	Zh         string   `json:"zh"`
	En         string   `json:"en"`
	Origin     string   `json:"origin"` // seed | split | merged
	SplitFrom  string   `json:"splitFrom,omitempty"`
	MergedFrom []string `json:"mergedFrom,omitempty"`
	Rev        int      `json:"rev"`
}

// LineageOp records a structural identity operation (split/merge).
type LineageOp struct {
	Type    string   `json:"type"` // split | merge
	CID     string   `json:"cid"`  // primary affected / survivor CID
	From    string   `json:"from,omitempty"`
	Into    []string `json:"into,omitempty"`
	Retired string   `json:"retired,omitempty"`
	Lang    string   `json:"lang,omitempty"`
	Offset  int      `json:"offset,omitempty"`
	Mapped  int      `json:"mappedOffset,omitempty"`
	At      int64    `json:"at"`
}

// SyncItem is one concept submitted for bilingual sync.
type SyncItem struct {
	CID      string `json:"cid"`
	Zh       string `json:"zh"`
	En       string `json:"en"`
	Rev      int    `json:"rev"`
	MockFail bool   `json:"mockFail,omitempty"`
}

// ChaosConfig is the deterministic mock failure injection policy carried by a
// sync request. Failures are repeatable: a CID injected with failOnce fails
// only on its first attempt for a given content hash.
type ChaosConfig struct {
	Enabled  bool     `json:"enabled"`
	FailCIDs []string `json:"failCids,omitempty"`
	FailOnce bool     `json:"failOnce"`
	Code     string   `json:"code,omitempty"`
}

// SyncRequest is the POST /api/sync body.
type SyncRequest struct {
	Source     Source       `json:"source"`
	Mode       string       `json:"mode"`   // filtered-changes | all | retry
	Filter     string       `json:"filter"` // changed | all | failed
	RunLabel   string       `json:"runLabel,omitempty"`
	Chaos      *ChaosConfig `json:"chaos,omitempty"`
	LineageOps []LineageOp  `json:"lineageOps,omitempty"`
	Items      []SyncItem   `json:"items"`
}

// ItemStatus values.
const (
	StatusSuccess = "success"
	StatusFailed  = "failed"
	StatusSkipped = "skipped"
)

// ItemRecord is the traceable per-concept result inside a sync run.
type ItemRecord struct {
	Seq         int    `json:"seq"`
	RunID       string `json:"runId"`
	RunSeq      int    `json:"runSeq"`
	CID         string `json:"cid"`
	Status      string `json:"status"`
	Code        string `json:"code,omitempty"`
	Message     string `json:"message,omitempty"`
	Attempt     int    `json:"attempt"`
	ContentHash string `json:"contentHash"`
	Rev         int    `json:"rev"`
	DurationMS  int64  `json:"durationMs"`
	UpstreamID  string `json:"upstreamId,omitempty"`
	Trigger     string `json:"trigger"`
	At          int64  `json:"at"`
}

// Run is one bilingual sync execution with full per-item traceability.
type Run struct {
	ID         string       `json:"id"`
	Seq        int          `json:"seq"`
	StartedAt  int64        `json:"startedAt"`
	FinishedAt int64        `json:"finishedAt"`
	Source     Source       `json:"source"`
	Mode       string       `json:"mode"`
	Filter     string       `json:"filter"`
	Label      string       `json:"label,omitempty"`
	Total      int          `json:"total"`
	Success    int          `json:"success"`
	Failed     int          `json:"failed"`
	Skipped    int          `json:"skipped"`
	LineageOps []LineageOp  `json:"lineageOps,omitempty"`
	Items      []ItemRecord `json:"items"`
}

// RequestLog is one HTTP call recorded with its provenance.
type RequestLog struct {
	Seq        int     `json:"seq"`
	At         int64   `json:"at"`
	Method     string  `json:"method"`
	Path       string  `json:"path"`
	Status     int     `json:"status"`
	DurationMS int64   `json:"durationMs"`
	Source     *Source `json:"source,omitempty"`
	RunID      string  `json:"runId,omitempty"`
}

// Checkpoint records the last successfully synced content version of a CID.
// A repeated run with the same content hash skips the completed item.
type Checkpoint struct {
	CID         string `json:"cid"`
	ContentHash string `json:"contentHash"`
	RunID       string `json:"runId"`
	UpstreamID  string `json:"upstreamId"`
	Attempts    int    `json:"attempts"`
	At          int64  `json:"at"`
}

// DocumentResponse is the seeded bilingual document served by the mock API.
type DocumentResponse struct {
	DocumentID string    `json:"documentId"`
	Title      string    `json:"title"`
	LanguageA  string    `json:"languageA"`
	LanguageB  string    `json:"languageB"`
	Blocks     []Concept `json:"blocks"`
	SeedNote   string    `json:"seedNote"`
}

// ResetResponse is returned by POST /api/reset for repeatable verification.
type ResetResponse struct {
	OK       bool             `json:"ok"`
	ResetAt  int64            `json:"resetAt"`
	Document DocumentResponse `json:"document"`
	Cleared  []string         `json:"cleared"`
}

// StateResponse aggregates the mock API's traceable state.
type StateResponse struct {
	Runs        []Run        `json:"runs"`
	Requests    []RequestLog `json:"requests"`
	Checkpoints []Checkpoint `json:"checkpoints"`
	ItemRecords []ItemRecord `json:"itemRecords"`
}
