package mapping

// HeaderNode describes one node of a multi-level header tree.
// Only leaf nodes carry data and can be mapped to a target field.
type HeaderNode struct {
	ID       string       `json:"id"`
	Label    string       `json:"label"`
	Children []HeaderNode `json:"children,omitempty"`
	Leaf     *LeafMeta    `json:"leaf,omitempty"`
}

// LeafMeta is present only on leaf nodes.
type LeafMeta struct {
	SourceType string `json:"sourceType"` // string | number | bool | date
	Path       string `json:"path"`       // human-readable group path
}

// IsLeaf reports whether the node is a data-bearing leaf.
func (n HeaderNode) IsLeaf() bool {
	return len(n.Children) == 0 && n.Leaf != nil
}

// TargetField is a destination field that a leaf header may map to.
type TargetField struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Type     string `json:"type"` // string | number | bool | date
	Required bool   `json:"required"`
}

// Binding associates one leaf header (by stable field identity) with a target.
// targetID empty string means the leaf is currently unmapped.
type Binding struct {
	LeafID   string `json:"leafId"`
	TargetID string `json:"targetId"`
}

// Severity levels for a detected conflict.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Conflict kinds surfaced separately in the conflict workbench.
const (
	KindDuplicate = "duplicate_target"
	KindMissing   = "missing_field"
	KindType      = "type_conflict"
)

// Conflict describes one mapping problem.
type Conflict struct {
	Kind     string   `json:"kind"`
	Severity string   `json:"severity"`
	Message  string   `json:"message"`
	LeafIDs  []string `json:"leafIds,omitempty"`
	TargetID string   `json:"targetId,omitempty"`
	Expected string   `json:"expectedType,omitempty"`
	Actual   string   `json:"actualType,omitempty"`
}

// Snapshot captures a confirmed header tree and binding set so it can be
// restored by undo. Snapshots are keyed by stable field identities, not by
// on-screen position.
type Snapshot struct {
	ID       int          `json:"id"`
	Reason   string       `json:"reason"`
	Tree     []HeaderNode `json:"tree"`
	Bindings []Binding    `json:"bindings"`
}

// HistoryEntry is the read-only record of one apply action.
type HistoryEntry struct {
	ID          int      `json:"id"`
	Source      string   `json:"source"`
	EntryID     string   `json:"entryId"`
	AppliedAt   string   `json:"appliedAt"`
	BindingKeys []string `json:"bindingKeys"`
	ConflictCnt int      `json:"conflictCount"`
	Undoable    bool     `json:"undoable"`
}

// RequestRecord is what the Go interface stub records for every request.
type RequestRecord struct {
	Seq      int    `json:"seq"`
	At       string `json:"at"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Source   string `json:"source"`
	EntryID  string `json:"entryId"`
	Reason   string `json:"reason,omitempty"`
	Status   int    `json:"status"`
	HasError bool   `json:"hasError"`
}
