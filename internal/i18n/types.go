package i18n

import "time"

// Catalog is the full set of resource bundles keyed by locale, e.g.
// "zh-CN", "zh", "en". A translation value may be the empty string: an
// empty string means the key is *defined* at that source, but it is not a
// valid translation and must never be selected during fallback.
type Catalog map[string]map[string]string

// SourceStatus describes how one candidate source was evaluated.
type SourceStatus string

const (
	// StatusHit means a non-empty translation was found and selected.
	StatusHit SourceStatus = "hit"
	// StatusEmpty means the key was defined but its value was "".
	// It is reported so the decision is traceable, but cannot be a fallback.
	StatusEmpty SourceStatus = "empty"
	// StatusMissing means the key was not defined at that source at all.
	StatusMissing SourceStatus = "missing"
	// StatusAbsent means the source bundle itself does not exist.
	StatusAbsent SourceStatus = "absent"
)

// Step records the evaluation of a single candidate source in order.
type Step struct {
	Locale string       `json:"locale"`
	Kind   string       `json:"kind"`   // regional | base | default
	Status SourceStatus `json:"status"` // hit | empty | missing | absent
	Value  string       `json:"value,omitempty"`
	Reason string       `json:"reason"`
}

// Explanation is the full trace of a translation key lookup.
type Explanation struct {
	Key             string `json:"key"`
	RequestedLocale string `json:"requestedLocale"`
	ResolvedLocale  string `json:"resolvedLocale,omitempty"`
	Value           string `json:"value"`
	Found           bool   `json:"found"`
	Chain           []Step `json:"chain"`
	Reason          string `json:"reason"`
}

// Snapshot is an immutable, versioned view of the catalog.
type Snapshot struct {
	Version   int       `json:"version"`
	Catalog   Catalog   `json:"catalog"`
	Default   string    `json:"defaultLocale"`
	UpdatedAt time.Time `json:"updatedAt"`
	Note      string    `json:"note,omitempty"`
}

// PatchOp mutates a single cell. Value of nil pointer means delete the key;
// empty string means define-but-empty (still stored, still reported).
type PatchOp struct {
	Locale string  `json:"locale"`
	Key    string  `json:"key"`
	Value  *string `json:"value"`
}

// PatchResult reports what changed and which keys need recomputation.
type PatchResult struct {
	Version      int      `json:"version"`
	AffectedKeys []string `json:"affectedKeys"`
	Deleted      bool     `json:"deleted"`
	Note         string   `json:"note,omitempty"`
}

// VersionDiff compares two catalog versions.
type VersionDiff struct {
	FromVersion int      `json:"fromVersion"`
	ToVersion   int      `json:"toVersion"`
	Changes     []Change `json:"changes"`
}

// Change is a single cell-level difference between two versions.
type Change struct {
	Locale   string  `json:"locale"`
	Key      string  `json:"key"`
	OldValue *string `json:"oldValue"` // nil means it did not exist
	NewValue *string `json:"newValue"` // nil means it was deleted
}
