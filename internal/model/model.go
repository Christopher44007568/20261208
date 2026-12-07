package model

// Edge kinds supported by the constrained flowchart editor.
const (
	EdgeSequence = "sequence" // 顺序
	EdgeMutex    = "mutex"    // 互斥
	EdgeFallback = "fallback" // 回退
)

// Node is a single flowchart step. Layout (X/Y, Width/Height) and
// Collapsed are presentation state; they never alter graph semantics.
type Node struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	ParentID  string `json:"parentId,omitempty"`
	Collapsed bool   `json:"collapsed"`
}

// Edge connects two nodes. RuleID/RuleVersion bind a sequence edge to a
// specific rule version used by the example run.
type Edge struct {
	ID          string `json:"id"`
	From        string `json:"from"`
	To          string `json:"to"`
	Kind        string `json:"kind"`
	RuleID      string `json:"ruleId,omitempty"`
	RuleVersion int    `json:"ruleVersion,omitempty"`
	Label       string `json:"label,omitempty"`
}

// RuleVersion is one immutable version of a business rule.
type RuleVersion struct {
	Version int    `json:"version"`
	When    string `json:"when"`
	Note    string `json:"note"`
}

// Rule groups its versions; Current selects the active version.
type Rule struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Current  int           `json:"current"`
	Versions []RuleVersion `json:"versions"`
}

// Graph is the full editor document.
type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
	Rules []Rule `json:"rules"`
}

// Diagnostic levels.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Diagnostic describes one validation finding. Refs always point back to
// the original node/edge objects so every difference is traceable.
type Diagnostic struct {
	Code     string   `json:"code"`
	Severity string   `json:"severity"`
	Message  string   `json:"message"`
	NodeIDs  []string `json:"nodeIds,omitempty"`
	EdgeIDs  []string `json:"edgeIds,omitempty"`
	Cycle    []string `json:"cycle,omitempty"`
}

// Op kinds accepted inside a transaction.
const (
	OpAddNode    = "add_node"
	OpUpdateNode = "update_node"
	OpRemoveNode = "remove_node"
	OpAddEdge    = "add_edge"
	OpRemoveEdge = "remove_edge"
	OpSetRule    = "set_rule_current"
)

// Op is one atomic change inside a transaction.
type Op struct {
	Type   string `json:"type"`
	Node   *Node  `json:"node,omitempty"`
	Edge   *Edge  `json:"edge,omitempty"`
	RuleID string `json:"ruleId,omitempty"`
	Value  int    `json:"value,omitempty"`
}

// Diff is the before/after trace of one object within a transaction.
// Before is nil for additions, After is nil for removals.
type Diff struct {
	ObjectType string      `json:"objectType"` // node | edge | rule
	ObjectID   string      `json:"objectId"`
	Action     string      `json:"action"` // add | remove | update
	Before     interface{} `json:"before,omitempty"`
	After      interface{} `json:"after,omitempty"`
}

// TxRequest is a batch of operations committed as one transaction.
type TxRequest struct {
	Reason string `json:"reason,omitempty"`
	Ops    []Op   `json:"ops"`
}

// TxResponse reports the commit result. On failure Committed is false and
// the graph is untouched; Diffs still describe what the failed attempt
// would have changed, each linked to its original object.
type TxResponse struct {
	Committed   bool         `json:"committed"`
	TxID        string       `json:"txId"`
	Error       string       `json:"error,omitempty"`
	Diffs       []Diff       `json:"diffs"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Graph       *Graph       `json:"graph,omitempty"`
	UndoID      string       `json:"undoId,omitempty"`
}

// Record is one HTTP audit entry, returned by /api/records in call order.
type Record struct {
	Seq      int               `json:"seq"`
	Time     string            `json:"time"`
	Method   string            `json:"method"`
	Path     string            `json:"path"`
	Status   int               `json:"status"`
	Duration string            `json:"duration"`
	TxID     string            `json:"txId,omitempty"`
	Metadata map[string]string `json:"metadata,omitempty"`
}
