package snapshot

import "time"

// Entity is one stable record inside a snapshot. The ID is the stable
// identity used to align records across snapshots, so reordering rows never
// looks like deleting and re-creating them.
type Entity struct {
	ID     string         `json:"id"`
	Fields map[string]any `json:"fields"`
}

// Snapshot is an immutable, named capture of a set of entities.
type Snapshot struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	Entities  []Entity  `json:"entities"`
}

// FieldChange describes one field whose value differs between two aligned
// entities. Move-only entities have no field changes.
type FieldChange struct {
	Field string `json:"field"`
	Base  any    `json:"base"`
	Head  any    `json:"head"`
}

// EntityChange is the field-level comparison of one aligned entity pair.
type EntityChange struct {
	ID         string        `json:"id"`
	BaseIndex  int           `json:"baseIndex"`
	HeadIndex  int           `json:"headIndex"`
	Moved      bool          `json:"moved"`
	Fields     []FieldChange `json:"fields"`
	BaseEntity Entity        `json:"baseEntity"`
	HeadEntity Entity        `json:"headEntity"`
}

// EntityKind is the row-level classification of a diff entry.
type EntityKind string

const (
	KindAdded     EntityKind = "added"
	KindDeleted   EntityKind = "deleted"
	KindMoved     EntityKind = "moved"
	KindChanged   EntityKind = "changed"
	KindUnchanged EntityKind = "unchanged"
)

// DiffEntry is one row of the comparison. It covers added/deleted entities as
// well as aligned pairs that may be moved, value-changed, both, or unchanged.
type DiffEntry struct {
	Kind      EntityKind    `json:"kind"`
	ID        string        `json:"id"`
	BaseIndex int           `json:"baseIndex"`
	HeadIndex int           `json:"headIndex"`
	Moved     bool          `json:"moved"`
	Base      *Entity       `json:"base,omitempty"`
	Head      *Entity       `json:"head,omitempty"`
	Fields    []FieldChange `json:"fields,omitempty"`
}

// Diff is the full comparison of a base snapshot against a head snapshot.
type Diff struct {
	BaseName  string      `json:"baseName"`
	HeadName  string      `json:"headName"`
	Entries   []DiffEntry `json:"entries"`
	Added     int         `json:"added"`
	Deleted   int         `json:"deleted"`
	Moved     int         `json:"moved"`
	Changed   int         `json:"changed"`
	Unchanged int         `json:"unchanged"`
}
