package outline

// Link is an internal cross-reference found in a node's body.
type Link struct {
	ID       string `json:"id"`
	FileID   string `json:"fileId"`   // file that contains the link
	NodeID   string `json:"nodeId"`   // heading node that contains the link
	Text     string `json:"text"`     // display text
	Target   string `json:"target"`   // current target, e.g. "guide.md#intro/setup"
	TargetID string `json:"targetId"` // resolved heading node id, "" if dangling
}

// Node is a heading in the outline tree. Anchors are path-based, so moving
// a node changes the anchors of the node and all of its descendants.
type Node struct {
	ID       string  `json:"id"`
	Slug     string  `json:"slug"`
	Title    string  `json:"title"`
	Level    int     `json:"level"`
	Body     string  `json:"body"`
	Links    []*Link `json:"links"`
	Children []*Node `json:"children,omitempty"`
}

// File is one document of the multi-file outline.
type File struct {
	ID   string  `json:"id"`
	Name string  `json:"name"` // e.g. "guide.md"
	Root []*Node `json:"root"`
}

// Anchor returns the full path anchor of a node given its ancestor slugs.
func Anchor(fileName string, ancestorSlugs []string) string {
	out := fileName + "#"
	for i, s := range ancestorSlugs {
		if i > 0 {
			out += "/"
		}
		out += s
	}
	return out
}

// LinkChange describes one internal link rewrite caused by a reorder.
type LinkChange struct {
	LinkID      string `json:"linkId"`
	FileID      string `json:"fileId"`
	FileName    string `json:"fileName"`
	NodeID      string `json:"nodeId"`
	NodeTitle   string `json:"nodeTitle"`
	Text        string `json:"text"`
	OldTarget   string `json:"oldTarget"`
	NewTarget   string `json:"newTarget"`
	InCollapsed bool   `json:"inCollapsed"` // link lives inside a collapsed chapter
}

// MoveOp is a reorder request: move nodeID under newParentID ("" = file root
// of newFileID) at index, applying levelDelta (promote/demote).
type MoveOp struct {
	NodeID      string `json:"nodeId"`
	NewFileID   string `json:"newFileId"`
	NewParentID string `json:"newParentId"`
	Index       int    `json:"index"`
	LevelDelta  int    `json:"levelDelta"`
}

// ChangeLogEntry is one committed, versioned mutation.
type ChangeLogEntry struct {
	Version   int          `json:"version"`
	Seq       int          `json:"seq"`
	Kind      string       `json:"kind"` // "move" | "undo"
	Op        MoveOp       `json:"op"`
	Affected  []LinkChange `json:"affected"`
	UndoneSeq int          `json:"undoneSeq,omitempty"`
}
