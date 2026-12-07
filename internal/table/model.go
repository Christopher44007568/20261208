package table

// Record is one row of the hierarchical table. The hierarchy is stored with
// ParentID: a node with an empty ParentID is a root. ChildOrder defines the
// ordering among siblings.
type Record struct {
	ID         string         `json:"id"`
	ParentID   string         `json:"parentId"`
	ChildOrder int            `json:"childOrder"`
	Name       string         `json:"name"`
	Values     map[string]any `json:"values"`
	// Refs holds references to other record IDs (foreign-key style).
	Refs []string `json:"refs"`
	// Selected is the persisted selection state. It survives collapsing the
	// parent node and filtering, because the model never clears it on view ops.
	Selected bool `json:"selected"`
	// SkipReason is non-empty when the user explicitly skips this object in
	// the hierarchical table flow.
	SkipReason string `json:"skipReason,omitempty"`
}

// Column describes a table column. Pinned columns are rendered in a fixed
// left/right strip by the frontend.
type Column struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Pinned    string `json:"pinned,omitempty"`    // "", "left", "right"
	Aggregate string `json:"aggregate,omitempty"` // "", "sum", "count"
}

// Aggregate is the recomputed rollup for one record and one column.
type Aggregate struct {
	RecordID string  `json:"recordId"`
	Key      string  `json:"key"`
	Self     float64 `json:"self"`
	Total    float64 `json:"total"` // self + descendants (hidden rows included)
}

// Table is the serialized view returned to the frontend.
type Table struct {
	Records    []*Record         `json:"records"`
	Columns    []*Column         `json:"columns"`
	Aggregates []Aggregate       `json:"aggregates"`
	Paths      map[string]string `json:"paths"`
	Version    int               `json:"version"`
}
