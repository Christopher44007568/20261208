// Package cascade implements a local CSS cascade conflict analyzer: selector
// specificity, cascade layers, inheritance sources, resource/hidden gating,
// affected-element diffs and dependency-boundary localization.
package cascade

import "crypto/sha256"
import "encoding/hex"

// Specificity is the CSS selector specificity tuple.
// Index 0 is the inline-style flag, 1 = IDs, 2 = classes/attributes/pseudo-classes,
// 3 = type selectors/pseudo-elements.
type Specificity [4]int

func (s Specificity) String() string {
	if s[0] > 0 {
		return "inline"
	}
	return itoa(s[1]) + "-" + itoa(s[2]) + "-" + itoa(s[3])
}

// Compare returns -1 if s < o, 0 if equal, 1 if s > o (lexicographic).
func (s Specificity) Compare(o Specificity) int {
	for i := range s {
		if s[i] != o[i] {
			if s[i] < o[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// Layer describes a declared cascade layer. LayerIndex follows @layer order;
// unlayered rules use LayerIndex = -1.
type Layer struct {
	Name       string `json:"name"`
	Index      int    `json:"index"`
	DeclaredAt int    `json:"declaredAt"`
}

// Declaration is a single property:value pair inside a rule.
type Declaration struct {
	Property     string        `json:"property"`
	RawValue     string        `json:"rawValue"`
	Value        string        `json:"value"`
	Important    bool          `json:"important"`
	Line         int           `json:"line"`
	VarRefs      []string      `json:"varRefs,omitempty"`
	ResourceRefs []ResourceRef `json:"resourceRefs,omitempty"`
	GatedBy      []string      `json:"gatedBy,omitempty"`
}

// ResourceRef links a declaration value to a modeled resource.
type ResourceRef struct {
	ResourceID string `json:"resourceId"`
	Kind       string `json:"kind"`
	Target     string `json:"target"`
}

// Resource is a font / component package / asset whose load state gates diagnostics.
type Resource struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"` // font | component | asset
	Label         string `json:"label"`
	Ref           string `json:"ref"`
	Loaded        bool   `json:"loaded"`
	DefaultLoaded bool   `json:"defaultLoaded"`
	SheetID       string `json:"sheetId,omitempty"`
	Note          string `json:"note,omitempty"`
}

// Stylesheet is a parsed-or-seed stylesheet. Resource-bound sheets are only
// participated in analysis when their resource is loaded.
type Stylesheet struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Source     string `json:"source"`
	ResourceID string `json:"resourceId,omitempty"`
	Editable   bool   `json:"editable"`
}

// Node is a demo DOM node.
type Node struct {
	ID       string            `json:"id"`
	Tag      string            `json:"tag"`
	Attrs    map[string]string `json:"attrs,omitempty"`
	Text     string            `json:"text,omitempty"`
	Children []*Node           `json:"children,omitempty"`
	ParentID string            `json:"parentId,omitempty"`
}

// BackgroundEvent is an async/background style change pushed into the scene.
type BackgroundEvent struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Description  string `json:"description"`
	CSS          string `json:"css"`
	ResourceID   string `json:"resourceId,omitempty"`
	TargetNodeID string `json:"targetNodeId,omitempty"`
}

// Scene is the fixed demo document the checker diagnoses.
type Scene struct {
	ID              string            `json:"id"`
	Title           string            `json:"title"`
	Subtitle        string            `json:"subtitle"`
	Layers          []string          `json:"layers"`
	DOM             *Node             `json:"dom"`
	Resources       []Resource        `json:"resources"`
	Sheets          []Stylesheet      `json:"sheets"`
	CSS             string            `json:"css"`
	Background      []BackgroundEvent `json:"backgroundEvents"`
	DefaultSelected string            `json:"defaultSelected"`
	TrackedProps    []string          `json:"trackedProperties"`
	DOMHTML         string            `json:"domHtml"`
}

// Candidate is one declaration competing for one element+property.
type Candidate struct {
	Property        string        `json:"property"`
	NodeID          string        `json:"nodeId"`
	RuleID          string        `json:"ruleId"`
	RuleLabel       string        `json:"ruleLabel,omitempty"`
	Selector        string        `json:"selector"`
	Layer           string        `json:"layer,omitempty"`
	LayerIndex      int           `json:"layerIndex"`
	Specificity     Specificity   `json:"specificity"`
	SpecificityText string        `json:"specificityText"`
	Value           string        `json:"value"`
	RawValue        string        `json:"rawValue"`
	Important       bool          `json:"important"`
	Origin          string        `json:"origin"` // author | inline
	SourceOrder     int           `json:"sourceOrder"`
	SourceLine      int           `json:"sourceLine"`
	StylesheetID    string        `json:"stylesheetId"`
	Gated           bool          `json:"gated"`
	GatedBy         []string      `json:"gatedBy,omitempty"`
	ResourceRefs    []ResourceRef `json:"resourceRefs,omitempty"`
	Winner          bool          `json:"winner"`
	DecidedBy       string        `json:"decidedBy,omitempty"`
	RankKey         []int         `json:"rankKey"`
}

// InheritanceStep is one node on an inheritance path.
type InheritanceStep struct {
	NodeID   string `json:"nodeId"`
	Tag      string `json:"tag"`
	Label    string `json:"label"`
	RuleID   string `json:"ruleId,omitempty"`
	Selector string `json:"selector,omitempty"`
	Value    string `json:"value"`
}

// InheritanceChain explains where an inherited value comes from.
type InheritanceChain struct {
	FromNodeID    string            `json:"fromNodeId"`
	FromLabel     string            `json:"fromLabel"`
	Property      string            `json:"property"`
	Value         string            `json:"value"`
	DeclaringRule *Candidate        `json:"declaringRule,omitempty"`
	Chain         []InheritanceStep `json:"chain"`
}

// PropertyTrace is the full cascade story for one element+property.
type PropertyTrace struct {
	Property    string            `json:"property"`
	Effective   string            `json:"effective"`
	Source      string            `json:"source"` // rule | inherit | initial
	Winner      *Candidate        `json:"winner,omitempty"`
	Candidates  []*Candidate      `json:"candidates"`
	Inheritance *InheritanceChain `json:"inheritance,omitempty"`
	ConflictID  string            `json:"conflictId,omitempty"`
	Gated       bool              `json:"gated"`
}

// Conflict is a contested property with distinct values.
type Conflict struct {
	ID             string       `json:"id"`
	NodeID         string       `json:"nodeId"`
	NodeLabel      string       `json:"nodeLabel"`
	Property       string       `json:"property"`
	Axis           string       `json:"axis"` // important | layer | specificity | order
	AxisLabel      string       `json:"axisLabel"`
	Title          string       `json:"title"`
	Description    string       `json:"description"`
	Winner         *Candidate   `json:"winner"`
	Contenders     []*Candidate `json:"contenders"`
	LoserRuleIDs   []string     `json:"loserRuleIds"`
	Severity       string       `json:"severity"`
	Suppressed     bool         `json:"suppressed"`
	SuppressReason string       `json:"suppressReason,omitempty"`
	ResourceIDs    []string     `json:"resourceIds,omitempty"`
	Background     bool         `json:"background"`
	EventID        string       `json:"eventId,omitempty"`
}

// SkippedItem records a node/conflict that must not produce a report.
type SkippedItem struct {
	Kind        string   `json:"kind"` // hidden-element | unloaded-component
	NodeID      string   `json:"nodeId,omitempty"`
	NodeLabel   string   `json:"nodeLabel,omitempty"`
	Reason      string   `json:"reason"`
	ConflictIDs []string `json:"conflictIds,omitempty"`
	Count       int      `json:"count,omitempty"`
}

// ElementReport is the per-node diagnosis.
type ElementReport struct {
	NodeID       string          `json:"nodeId"`
	Tag          string          `json:"tag"`
	Label        string          `json:"label"`
	SelectorPath string          `json:"selectorPath"`
	Visible      bool            `json:"visible"`
	HiddenReason string          `json:"hiddenReason,omitempty"`
	Properties   []PropertyTrace `json:"properties"`
	ConflictIDs  []string        `json:"conflictIds"`
}

// Change is one before/after value difference.
type Change struct {
	Property string `json:"property"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Kind     string `json:"kind"` // value | conflict-added | conflict-removed
}

// AffectedElement aggregates changes for one node after a rule edit.
type AffectedElement struct {
	NodeID          string   `json:"nodeId"`
	Label           string   `json:"label"`
	Changes         []Change `json:"changes"`
	AddedConflict   []string `json:"addedConflictIds"`
	RemovedConflict []string `json:"removedConflictIds"`
}

// Affected is the recomputed impact of an edit round.
type Affected struct {
	Basis              string            `json:"basis"` // baseline-seed | previous-round
	Elements           []AffectedElement `json:"elements"`
	ElementIDs         []string          `json:"elementIds"`
	AddedConflictIDs   []string          `json:"addedConflictIds"`
	RemovedConflictIDs []string          `json:"removedConflictIds"`
	ChangedProperties  []string          `json:"changedProperties"`
	TotalChanges       int               `json:"totalChanges"`
}

// BoundaryEdge is a dependency-graph edge.
type BoundaryEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"` // injects | declares | matches | inherits | uses-resource | in-layer | enters-conflict
}

// BoundaryTier groups boundary nodes by distance from the background change.
type BoundaryTier struct {
	Level   int      `json:"level"`
	Title   string   `json:"title"`
	NodeIDs []string `json:"nodeIds"`
}

// Boundary localizes the dependency footprint of a background change.
type Boundary struct {
	EventID          string         `json:"eventId"`
	EventLabel       string         `json:"eventLabel"`
	Title            string         `json:"title"`
	Summary          string         `json:"summary"`
	EntryConflictIDs []string       `json:"entryConflictIds"`
	RootRuleIDs      []string       `json:"rootRuleIds"`
	RuleIDs          []string       `json:"ruleIds"`
	ElementIDs       []string       `json:"elementIds"`
	PropertyNames    []string       `json:"propertyNames"`
	ResourceIDs      []string       `json:"resourceIds"`
	LayerNames       []string       `json:"layerNames"`
	Edges            []BoundaryEdge `json:"edges"`
	Tiers            []BoundaryTier `json:"tiers"`
}

// BackgroundState echoes the applied background event.
type BackgroundState struct {
	Event            BackgroundEvent `json:"event"`
	AppliedCSS       string          `json:"appliedCss"`
	EnteredConflicts []string        `json:"enteredConflictIds"`
}

// StepTiming holds phase durations in milliseconds.
type StepTiming struct {
	ParseMs   float64 `json:"parseMs"`
	MatchMs   float64 `json:"matchMs"`
	CascadeMs float64 `json:"cascadeMs"`
	InheritMs float64 `json:"inheritMs"`
	DiffMs    float64 `json:"diffMs"`
	TotalMs   float64 `json:"totalMs"`
	CacheHit  bool    `json:"cacheHit"`
}

// CacheInfo describes the diagnostic cache state.
type CacheInfo struct {
	Key     string `json:"key"`
	Hit     bool   `json:"hit"`
	Entries int    `json:"entries"`
	Hits    int    `json:"hits"`
	Misses  int    `json:"misses"`
}

// Report is the full analyzer output.
type Report struct {
	OK          bool             `json:"ok"`
	Sequence    int              `json:"sequence"`
	CSSHash     string           `json:"cssHash"`
	Layers      []Layer          `json:"layers"`
	Nodes       []NodeView       `json:"nodes"`
	Elements    []ElementReport  `json:"elements"`
	Conflicts   []*Conflict      `json:"conflicts"`
	Suppressed  []*Conflict      `json:"suppressed"`
	Skipped     []SkippedItem    `json:"skipped"`
	Resources   []Resource       `json:"resources"`
	Affected    *Affected        `json:"affected,omitempty"`
	Boundary    *Boundary        `json:"boundary,omitempty"`
	Background  *BackgroundState `json:"background,omitempty"`
	PreviewCSS  string           `json:"previewCss"`
	Measurement StepTiming       `json:"measurement"`
	Cache       CacheInfo        `json:"cache"`
	SelectedID  string           `json:"selectedId,omitempty"`
	Message     string           `json:"message,omitempty"`
}

// NodeView is a flattened DOM node for the frontend tree.
type NodeView struct {
	ID       string   `json:"id"`
	Tag      string   `json:"tag"`
	Label    string   `json:"label"`
	Depth    int      `json:"depth"`
	ParentID string   `json:"parentId,omitempty"`
	Classes  []string `json:"classes"`
	Hidden   bool     `json:"hidden"`
	Text     string   `json:"text,omitempty"`
}

// Input is an analysis request.
type Input struct {
	CSS        string
	Resources  map[string]bool // id -> loaded override; nil uses scene defaults
	Background *BackgroundEvent
	SelectedID string
	Sequence   int
	CacheKey   string
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:16]
}
