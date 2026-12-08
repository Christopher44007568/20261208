package model

// Blocked reasons. Each code maps to a concrete, human readable explanation.
const (
	ReasonNodeRemoved       = "node-removed"
	ReasonHiddenAttr        = "hidden-attr"
	ReasonDisplayNone       = "display-none"
	ReasonVisibilityHidden  = "visibility-hidden"
	ReasonZeroSize          = "zero-size"
	ReasonControlDisabled   = "control-disabled"
	ReasonAriaDisabled      = "aria-disabled"
	ReasonInert             = "inert-subtree"
	ReasonTabindexNegative  = "tabindex-negative"
	ReasonInvisibleAncestor = "ancestor-invisible"
	ReasonOverlayTrap       = "overlay-trap"
	ReasonNotInDOM          = "not-in-dom"
)

// SnapshotNode is one focusable-ish control collected by the client.
type SnapshotNode struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	TagName        string `json:"tagName"`
	Role           string `json:"role,omitempty"`
	TabIndex       int    `json:"tabIndex"`
	HasTabIndex    bool   `json:"hasTabIndex"`
	DOMOrder       int    `json:"domOrder"`
	InDOM          bool   `json:"inDom"`
	Visible        bool   `json:"visible"`
	HiddenAttr     bool   `json:"hiddenAttr"`
	DisplayNone    bool   `json:"displayNone"`
	VisHidden      bool   `json:"visibilityHidden"`
	ZeroSize       bool   `json:"zeroSize"`
	Disabled       bool   `json:"disabled"`
	AriaDisabled   bool   `json:"ariaDisabled"`
	Inert          bool   `json:"inert"`
	InertAncestor  bool   `json:"inertAncestor"`
	InOverlay      string `json:"inOverlayId,omitempty"`
	AncestorHidden string `json:"ancestorHiddenId,omitempty"`
	Selector       string `json:"selector,omitempty"`
}

// Overlay describes an active modal/popover layer.
type Overlay struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Modal    bool   `json:"modal"`
	Open     bool   `json:"open"`
	Selector string `json:"selector,omitempty"`
}

// ChangeRecord is a DOM mutation that explains a focus path difference.
type ChangeRecord struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	TargetID    string `json:"targetId"`
	Selector    string `json:"selector,omitempty"`
	Description string `json:"description"`
}

// StackEntry is one entry of the focus back stack.
type StackEntry struct {
	NodeID string `json:"nodeId"`
	Label  string `json:"label"`
}

// AnalyzeRequest is the per-request payload. Every request is independent.
type AnalyzeRequest struct {
	SchemaVersion   string         `json:"schemaVersion"`
	RequestID       string         `json:"requestId"`
	BatchID         string         `json:"batchId,omitempty"`
	Title           string         `json:"title"`
	MutationLabel   string         `json:"mutationLabel,omitempty"`
	ClientSeq       int            `json:"clientSeq"`
	URL             string         `json:"url,omitempty"`
	ActiveID        string         `json:"activeId,omitempty"`
	PinnedID        string         `json:"pinnedId,omitempty"`
	RequestedTarget string         `json:"requestedTargetId,omitempty"`
	Nodes           []SnapshotNode `json:"nodes"`
	Overlays        []Overlay      `json:"overlays,omitempty"`
	BackStack       []StackEntry   `json:"backStack,omitempty"`
	Changes         []ChangeRecord `json:"changes,omitempty"`
}

// Blocker explains exactly why a node cannot receive focus.
type Blocker struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	SourceID string `json:"sourceId,omitempty"`
}

// AlternativeEntry is a suggested way to reach a blocked control.
type AlternativeEntry struct {
	Kind        string   `json:"kind"`
	TargetID    string   `json:"targetId"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Steps       []string `json:"steps"`
}

// TabNode is one entry in the computed Tab sequence.
type TabNode struct {
	Order        int      `json:"order"`
	NodeID       string   `json:"nodeId"`
	Label        string   `json:"label"`
	TabIndex     int      `json:"tabIndex"`
	Reachable    bool     `json:"reachable"`
	Scope        string   `json:"scope"`
	BlockerCodes []string `json:"blockerCodes,omitempty"`
}

// NodeResult is the per-node verdict.
type NodeResult struct {
	NodeID       string             `json:"nodeId"`
	Label        string             `json:"label"`
	Reachable    bool               `json:"reachable"`
	InTabOrder   bool               `json:"inTabOrder"`
	TabOrder     int                `json:"tabOrder"`
	InScopeOrder int                `json:"inScopeOrder"`
	Scope        string             `json:"scope"`
	Path         []string           `json:"path"`
	Blockers     []Blocker          `json:"blockers,omitempty"`
	Alternatives []AlternativeEntry `json:"alternatives,omitempty"`
}

// OverlayBoundary reports the active focus-trap scope.
type OverlayBoundary struct {
	Active        bool     `json:"active"`
	OverlayID     string   `json:"overlayId,omitempty"`
	Label         string   `json:"label,omitempty"`
	InsideIDs     []string `json:"inside"`
	OutsideCount  int      `json:"outsideCount"`
	OutsideSample []string `json:"outsideSample,omitempty"`
}

// AnalyzeResponse is the fully isolated, replayable response body.
type AnalyzeResponse struct {
	SchemaVersion string          `json:"schemaVersion"`
	RecordID      string          `json:"recordId"`
	RequestID     string          `json:"requestId"`
	BatchID       string          `json:"batchId,omitempty"`
	Title         string          `json:"title"`
	MutationLabel string          `json:"mutationLabel,omitempty"`
	ClientSeq     int             `json:"clientSeq"`
	Anchor        AnchorInfo      `json:"anchor"`
	TabOrder      []TabNode       `json:"tabOrder"`
	Nodes         []NodeResult    `json:"nodes"`
	Hidden        []HiddenControl `json:"hidden"`
	Overlay       OverlayBoundary `json:"overlay"`
	BackStack     []StackEntry    `json:"backStack"`
	Changes       []ChangeRecord  `json:"changes,omitempty"`
	Stats         Stats           `json:"stats"`
}

// AnchorInfo identifies the current focus node and whether it is pinned.
type AnchorInfo struct {
	NodeID    string `json:"nodeId"`
	Label     string `json:"label"`
	Pinned    bool   `json:"pinned"`
	Reachable bool   `json:"reachable"`
}

// HiddenControl explains a control that cannot receive focus.
type HiddenControl struct {
	NodeID       string             `json:"nodeId"`
	Label        string             `json:"label"`
	Blockers     []Blocker          `json:"blockers"`
	Alternatives []AlternativeEntry `json:"alternatives,omitempty"`
}

// Stats summarizes the analysis.
type Stats struct {
	Total          int `json:"total"`
	Reachable      int `json:"reachable"`
	Blocked        int `json:"blocked"`
	InTabOrder     int `json:"inTabOrder"`
	OverlayBlocked int `json:"overlayBlocked"`
	HiddenCount    int `json:"hiddenCount"`
}
