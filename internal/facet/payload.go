package facet

// Payload is the directly-renderable mock payload handed to the explorer by
// the Go request proxy. The browser is a thin renderer: every count, state,
// reason, source and ordering decision is made here from one snapshot.
type Payload struct {
	OK          bool           `json:"ok"`
	Snapshot    SnapshotView   `json:"snapshot"`
	Conditions  []Condition    `json:"conditions"`
	TotalCount  int            `json:"totalCount"`
	ResultCount int            `json:"resultCount"`
	ResultOrder []string       `json:"resultOrder"`
	Records     []Record       `json:"records"`
	Facets      []FacetView    `json:"facets"`
	ActiveChips []ChipView     `json:"activeChips"`
	SkipAudit   []SkipItemView `json:"skipAudit"`
}

// SnapshotView is the snapshot identity echoed so the UI and tests can verify
// counts and rows share one snapshot.
type SnapshotView struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	BuiltAt     string `json:"builtAt"`
	Note        string `json:"note"`
	Digest      string `json:"digest"`
	RecordCount int    `json:"recordCount"`
	FacetCount  int    `json:"facetCount"`
}

// BlockerView explains one active condition that prevents an option from
// having hits. RestoredCount is how many candidates reappear if that single
// condition is cleared.
type BlockerView struct {
	FacetKey      string `json:"facetKey"`
	FacetLabel    string `json:"facetLabel"`
	Value         string `json:"value"`
	ValueLabel    string `json:"valueLabel"`
	Mode          Mode   `json:"mode"`
	ModeLabel     string `json:"modeLabel"`
	RestoredCount int    `json:"restoredCount"`
	Joint         bool   `json:"joint,omitempty"`
	Reason        string `json:"reason"`
	Source        Source `json:"source"`
}

// OptionView is one rendered facet option with its count and explanation.
type OptionView struct {
	Value         string        `json:"value"`
	Label         string        `json:"label"`
	Count         int           `json:"count"`
	BaselineCount int           `json:"baselineCount"`
	State         string        `json:"state"`
	Available     bool          `json:"available"`
	Skipped       bool          `json:"skipped"`
	SkipReason    string        `json:"skipReason,omitempty"`
	Reason        string        `json:"reason,omitempty"`
	Blockers      []BlockerView `json:"blockers"`
	Source        Source        `json:"source"`
}

// FacetView groups ordered options for one dimension.
type FacetView struct {
	Key         string       `json:"key"`
	Label       string       `json:"label"`
	Description string       `json:"description,omitempty"`
	ActiveCount int          `json:"activeCount"`
	Options     []OptionView `json:"options"`
}

// ChipView is an always-removable active condition. Even when the matching
// option row is disabled, skipped or otherwise hidden, the chip remains and
// its remove control works.
type ChipView struct {
	FacetKey   string `json:"facetKey"`
	FacetLabel string `json:"facetLabel"`
	Value      string `json:"value"`
	ValueLabel string `json:"valueLabel"`
	Mode       Mode   `json:"mode"`
	ModeLabel  string `json:"modeLabel"`
	Label      string `json:"label"`
	Skipped    bool   `json:"skipped,omitempty"`
	Source     Source `json:"source"`
}

// SkipItemView is one entry in the "skipped / unavailable reasons" audit.
// It is populated for payload-declared skipped options and for every option
// with zero facet hits at the current checkpoint, so reason and provenance
// remain inspectable after restoring a history checkpoint.
type SkipItemView struct {
	Kind       string        `json:"kind"`
	FacetKey   string        `json:"facetKey"`
	FacetLabel string        `json:"facetLabel"`
	Value      string        `json:"value"`
	ValueLabel string        `json:"valueLabel"`
	Selected   bool          `json:"selected"`
	Count      int           `json:"count"`
	Reason     string        `json:"reason"`
	Source     Source        `json:"source"`
	Blockers   []BlockerView `json:"blockers"`
}

// SkipKind constants for SkipItemView.Kind.
const (
	SkipKindPayloadSkipped  = "payload_skipped"
	SkipKindUnavailable     = "unavailable"
	SkipKindSelectedBlocked = "selected_blocked"
)
