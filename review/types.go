// Package review implements a multi-source field difference reviewer.
// Records from different version sources are aligned by primary key and
// reviewed field by field.
package review

import (
	"errors"
	"sort"
)

// Value is a single field value. Strings keep the model simple and stable
// across retries: a retried write of the same value is always idempotent.
type Value = string

// Record is one versioned row from a source, keyed by its primary key.
type Record struct {
	PK     string
	Fields map[string]Value
}

// Source is a named version origin (e.g. "v1", "v2", "import-a").
type Source struct {
	Name    string
	Records map[string]Record // primary key -> record
}

// FieldStatus classifies the per-field difference across sources.
type FieldStatus string

const (
	StatusIdentical FieldStatus = "identical" // all sources agree
	StatusDifferent FieldStatus = "different" // sources disagree on an existing field
	StatusAdded     FieldStatus = "added"     // field/record exists in some sources only
	StatusDeleted   FieldStatus = "deleted"   // field/record missing in some sources only
	StatusConflict  FieldStatus = "conflict"  // added in one source and deleted in another
)

// FieldDiff is the aligned difference for one (primary key, field) pair.
type FieldDiff struct {
	PK      string
	Field   string
	Status  FieldStatus
	Values  map[string]Value // source name -> value (absent if source lacks it)
	Present map[string]bool  // source name -> field present in that source
}

// DecisionState is the lifecycle of a per-field review decision.
type DecisionState string

const (
	DecisionPending   DecisionState = "pending"
	DecisionConfirmed DecisionState = "confirmed"
	DecisionRevoked   DecisionState = "revoked"
	DecisionFailed    DecisionState = "failed" // failure receipt received
)

// Decision records the user's per-field choice. Confirmed decisions carry a
// resolved value snapshot so undoing a neighbouring decision can never
// silently change an already confirmed field.
type Decision struct {
	PK       string
	Field    string
	Source   string // chosen source
	Value    Value  // resolved value snapshot at confirm time
	State    DecisionState
	OpID     string // idempotency key of the pending operation
	Revision uint64 // store revision when last mutated
}

// Receipt is an asynchronous acknowledgement for a pending operation.
// A failure receipt must never flip the visible state to success.
type Receipt struct {
	Epoch   uint64 // session epoch the receipt belongs to
	OpID    string // operation being acknowledged
	Success bool
}

// ErrConflictUnresolved is returned when a merge is attempted while
// add/delete conflicts (or other diffs) remain undecided.
var ErrConflictUnresolved = errors.New("review: unresolved conflicts remain")

// ErrStaleEpoch is returned when a callback from an old session arrives.
var ErrStaleEpoch = errors.New("review: stale session epoch")

// ErrStaleRevision is returned when a mutation targets an outdated revision.
var ErrStaleRevision = errors.New("review: stale base revision")

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func cloneRecord(r Record) Record {
	out := Record{PK: r.PK, Fields: make(map[string]Value, len(r.Fields))}
	for k, v := range r.Fields {
		out.Fields[k] = v
	}
	return out
}
