package builder

import "time"

type SampleData struct {
	Fields  []Field  `json:"fields"`
	Records []Record `json:"records"`
}

type FieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Field struct {
	Key     string        `json:"key"`
	Label   string        `json:"label"`
	Type    string        `json:"type"`
	Options []FieldOption `json:"options,omitempty"`
	Unit    string        `json:"unit,omitempty"`
	Min     *float64      `json:"min,omitempty"`
	Max     *float64      `json:"max,omitempty"`
}

type Record map[string]any

type Query struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Root    Node   `json:"root"`
}

type Node struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Field    string   `json:"field,omitempty"`
	Operator string   `json:"operator,omitempty"`
	Value    any      `json:"value,omitempty"`
	Min      any      `json:"min,omitempty"`
	Max      any      `json:"max,omitempty"`
	Values   []string `json:"values,omitempty"`
	Logic    string   `json:"logic,omitempty"`
	RefID    string   `json:"refId,omitempty"`
	Children []Node   `json:"children,omitempty"`
}

type Diagnostic struct {
	Code          string `json:"code"`
	Severity      string `json:"severity"`
	NodeID        string `json:"nodeId,omitempty"`
	Path          string `json:"path"`
	FieldPath     string `json:"fieldPath,omitempty"`
	Message       string `json:"message"`
	Suggestion    string `json:"suggestion,omitempty"`
	RelatedNodeID string `json:"relatedNodeId,omitempty"`
	RelatedPath   string `json:"relatedPath,omitempty"`
}

type Validation struct {
	Valid       bool         `json:"valid"`
	ErrorCount  int          `json:"errorCount"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	CyclePaths  [][]string   `json:"cyclePaths,omitempty"`
}

type Result struct {
	Count       int          `json:"count"`
	Total       int          `json:"total"`
	MatchedIDs  []string     `json:"matchedIds"`
	Rows        []Record     `json:"rows"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Validation  Validation   `json:"validation"`
	Blocked     bool         `json:"blocked"`
}

type SavedQuery struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Query            Query     `json:"query"`
	ResultCount      int       `json:"resultCount"`
	Total            int       `json:"total"`
	SelectedRecordID string    `json:"selectedRecordId,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
}

type SaveRequest struct {
	Name             string `json:"name"`
	Query            Query  `json:"query"`
	ResultCount      int    `json:"resultCount"`
	Total            int    `json:"total"`
	SelectedRecordID string `json:"selectedRecordId"`
	RequestedAt      string `json:"requestedAt"`
}

type EvaluateRequest struct {
	Query   Query `json:"query"`
	DelayMs int   `json:"delayMs"`
}
