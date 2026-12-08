package a11y

import "time"

// Node is one accessible object captured from the target page. Children carry
// the real parent-child relationship; IDs are sample data identifiers only.
type Node struct {
	ID          string   `json:"id"`
	Role        string   `json:"role"`
	Name        string   `json:"name"`
	States      []string `json:"states"`
	DOMID       string   `json:"domId,omitempty"`
	DOMPath     string   `json:"domPath,omitempty"`
	DOMSelector string   `json:"domSelector,omitempty"`
	Children    []*Node  `json:"children,omitempty"`
}

type DiffNode struct {
	ID          string   `json:"id"`
	Role        string   `json:"role"`
	Name        string   `json:"name"`
	States      []string `json:"states"`
	Path        string   `json:"path"`
	ParentID    string   `json:"parentId,omitempty"`
	ParentPath  string   `json:"parentPath,omitempty"`
	DOMID       string   `json:"domId,omitempty"`
	DOMPath     string   `json:"domPath,omitempty"`
	DOMSelector string   `json:"domSelector,omitempty"`
}

type FieldChange struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type Diff struct {
	ID           string        `json:"id"`
	Kind         string        `json:"kind"`
	Summary      string        `json:"summary"`
	Detail       string        `json:"detail"`
	Alignment    string        `json:"alignment"`
	Conflict     bool          `json:"conflict"`
	Status       string        `json:"status"`
	Before       *DiffNode     `json:"before,omitempty"`
	After        *DiffNode     `json:"after,omitempty"`
	ParentBefore *DiffNode     `json:"parentBefore,omitempty"`
	ParentAfter  *DiffNode     `json:"parentAfter,omitempty"`
	Fields       []FieldChange `json:"fields"`
	AffectedIDs  []string      `json:"affectedIds"`
}

type Summary struct {
	Total       int `json:"total"`
	Role        int `json:"role"`
	Name        int `json:"name"`
	State       int `json:"state"`
	Parent      int `json:"parent"`
	Added       int `json:"added"`
	Removed     int `json:"removed"`
	Conflict    int `json:"conflict"`
	Fixed       int `json:"fixed"`
	Matched     int `json:"matched"`
	BeforeNodes int `json:"beforeNodes"`
	AfterNodes  int `json:"afterNodes"`
}

type HistoryEntry struct {
	ID            string    `json:"id"`
	At            time.Time `json:"at"`
	Action        string    `json:"action"`
	Title         string    `json:"title"`
	Detail        string    `json:"detail"`
	Revision      int       `json:"revision"`
	DiffCount     int       `json:"diffCount"`
	ConflictCount int       `json:"conflictCount"`
	Archived      []Diff    `json:"archived,omitempty"`
	Recalculated  []string  `json:"recalculated,omitempty"`
}

type CaseMeta struct {
	BusinessNo  string `json:"businessNo"`
	CaseName    string `json:"caseName"`
	Route       string `json:"route"`
	ReleaseFrom string `json:"releaseFrom"`
	ReleaseTo   string `json:"releaseTo"`
	CapturedAt  string `json:"capturedAt"`
}

type DiffResponse struct {
	CaseMeta
	Strategy string         `json:"strategy"`
	Summary  Summary        `json:"summary"`
	Before   *Node          `json:"before"`
	After    *Node          `json:"after"`
	Diffs    []Diff         `json:"diffs"`
	History  []HistoryEntry `json:"history"`
	Revision int            `json:"revision"`
	ReadOnly bool           `json:"readOnly"`
}

type CaseOption struct {
	BusinessNo string `json:"businessNo"`
	CaseName   string `json:"caseName"`
	Route      string `json:"route"`
}
