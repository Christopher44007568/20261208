package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
)

// Column describes a stable comparison field.
type Column struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Type    string `json:"type"`
	Width   int    `json:"width"`
	Align   string `json:"align,omitempty"`
	Format  string `json:"format,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// Entity is one stable row in a version. Cells are keyed by column key.
type Entity struct {
	ID    string         `json:"id"`
	Cells map[string]any `json:"cells"`
}

// Version is an immutable snapshot of the comparison dataset.
type Version struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	ReleasedAt string   `json:"releasedAt"`
	Summary    string   `json:"summary"`
	Columns    []Column `json:"columns"`
	Rows       []Entity `json:"rows"`
}

// VersionMeta is the small version descriptor shown in selectors.
type VersionMeta struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	ReleasedAt string `json:"releasedAt"`
	RowCount   int    `json:"rowCount"`
	Summary    string `json:"summary"`
}

const (
	StatusSame      = "same"
	StatusChanged   = "changed"
	StatusOnlyLeft  = "only-left"
	StatusOnlyRight = "only-right"
)

// CellDiff captures both sources of a single entity/field comparison.
type CellDiff struct {
	ColumnKey    string `json:"columnKey"`
	Left         any    `json:"left"`
	Right        any    `json:"right"`
	LeftPresent  bool   `json:"leftPresent"`
	RightPresent bool   `json:"rightPresent"`
	Status       string `json:"status"`
}

// RowDiff keeps a row keyed by its stable entity ID.
type RowDiff struct {
	EntityID     string     `json:"entityId"`
	Label        string     `json:"label"`
	LeftPresent  bool       `json:"leftPresent"`
	RightPresent bool       `json:"rightPresent"`
	Cells        []CellDiff `json:"cells"`
	Changed      int        `json:"changed"`
	OnlyLeft     int        `json:"onlyLeft"`
	OnlyRight    int        `json:"onlyRight"`
	Same         int        `json:"same"`
}

type Stats struct {
	Rows           int `json:"rows"`
	CommonRows     int `json:"commonRows"`
	OnlyLeftRows   int `json:"onlyLeftRows"`
	OnlyRightRows  int `json:"onlyRightRows"`
	ChangedCells   int `json:"changedCells"`
	OnlyLeftCells  int `json:"onlyLeftCells"`
	OnlyRightCells int `json:"onlyRightCells"`
	SameCells      int `json:"sameCells"`
	TotalCells     int `json:"totalCells"`
}

type VersionRef struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	ReleasedAt string `json:"releasedAt"`
}

type Comparison struct {
	Left    VersionRef `json:"left"`
	Right   VersionRef `json:"right"`
	Columns []Column   `json:"columns"`
	Rows    []RowDiff  `json:"rows"`
	Stats   Stats      `json:"stats"`
}

// Dataset exposes immutable, ordered versions.
type Dataset struct {
	order    []string
	versions map[string]*Version
}

func NewDataset(versions []*Version) (*Dataset, error) {
	d := &Dataset{versions: make(map[string]*Version, len(versions))}
	for _, v := range versions {
		if v == nil || v.ID == "" {
			return nil, fmt.Errorf("version is missing an id")
		}
		if _, exists := d.versions[v.ID]; exists {
			return nil, fmt.Errorf("duplicate version %q", v.ID)
		}
		d.versions[v.ID] = v
		d.order = append(d.order, v.ID)
	}
	if len(d.order) < 2 {
		return nil, fmt.Errorf("at least two versions are required")
	}
	return d, nil
}

func (d *Dataset) Version(id string) (*Version, bool) {
	v, ok := d.versions[id]
	return v, ok
}

func (d *Dataset) Versions() []VersionMeta {
	out := make([]VersionMeta, 0, len(d.order))
	for _, id := range d.order {
		v := d.versions[id]
		out = append(out, VersionMeta{
			ID: v.ID, Label: v.Label, ReleasedAt: v.ReleasedAt,
			RowCount: len(v.Rows), Summary: v.Summary,
		})
	}
	return out
}

// Compare builds a comparison without mutating either version. Row and cell
// identity is always the stable entity ID / column key, never an array index.
func (d *Dataset) Compare(leftID, rightID string) (*Comparison, error) {
	left, ok := d.Version(leftID)
	if !ok {
		return nil, fmt.Errorf("unknown left version %q", leftID)
	}
	right, ok := d.Version(rightID)
	if !ok {
		return nil, fmt.Errorf("unknown right version %q", rightID)
	}
	if leftID == rightID {
		return nil, fmt.Errorf("left and right versions must differ")
	}

	columns := unionColumns(left.Columns, right.Columns)
	leftRows := indexRows(left.Rows)
	rightRows := indexRows(right.Rows)
	entityIDs := unionEntityIDs(left.Rows, right.Rows)

	cmp := &Comparison{
		Left:    VersionRef{ID: left.ID, Label: left.Label, ReleasedAt: left.ReleasedAt},
		Right:   VersionRef{ID: right.ID, Label: right.Label, ReleasedAt: right.ReleasedAt},
		Columns: columns,
	}
	cmp.Stats.Rows = len(entityIDs)
	cmp.Stats.TotalCells = len(entityIDs) * len(columns)

	for _, id := range entityIDs {
		lr, lok := leftRows[id]
		rr, rok := rightRows[id]
		row := RowDiff{EntityID: id, LeftPresent: lok, RightPresent: rok}
		switch {
		case lok && rok:
			cmp.Stats.CommonRows++
		case lok:
			cmp.Stats.OnlyLeftRows++
		case rok:
			cmp.Stats.OnlyRightRows++
		}
		row.Label = entityLabel(id, lr, rr, lok, rok)
		for _, col := range columns {
			cell := CellDiff{ColumnKey: col.Key}
			if lok {
				cell.Left, cell.LeftPresent = lr.Cells[col.Key]
			}
			if rok {
				cell.Right, cell.RightPresent = rr.Cells[col.Key]
			}
			switch {
			case cell.LeftPresent && cell.RightPresent:
				if reflect.DeepEqual(cell.Left, cell.Right) {
					cell.Status = StatusSame
					row.Same++
					cmp.Stats.SameCells++
				} else {
					cell.Status = StatusChanged
					row.Changed++
					cmp.Stats.ChangedCells++
				}
			case cell.LeftPresent:
				cell.Status = StatusOnlyLeft
				row.OnlyLeft++
				cmp.Stats.OnlyLeftCells++
			case cell.RightPresent:
				cell.Status = StatusOnlyRight
				row.OnlyRight++
				cmp.Stats.OnlyRightCells++
			default:
				cell.Status = StatusSame
				row.Same++
				cmp.Stats.SameCells++
			}
			row.Cells = append(row.Cells, cell)
		}
		cmp.Rows = append(cmp.Rows, row)
	}
	return cmp, nil
}

func unionColumns(a, b []Column) []Column {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]Column, 0, len(a)+len(b))
	for _, list := range [][]Column{a, b} {
		for _, col := range list {
			if seen[col.Key] {
				continue
			}
			seen[col.Key] = true
			out = append(out, col)
		}
	}
	return out
}

func indexRows(rows []Entity) map[string]Entity {
	out := make(map[string]Entity, len(rows))
	for _, row := range rows {
		out[row.ID] = row
	}
	return out
}

func unionEntityIDs(a, b []Entity) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]Entity{a, b} {
		for _, row := range list {
			if seen[row.ID] {
				continue
			}
			seen[row.ID] = true
			out = append(out, row.ID)
		}
	}
	return out
}

func entityLabel(id string, left, right Entity, lok, rok bool) string {
	for _, row := range []struct {
		ok bool
		e  Entity
	}{{lok, left}, {rok, right}} {
		if row.ok {
			if name, ok := row.e.Cells["name"].(string); ok && name != "" {
				return name
			}
		}
	}
	return id
}

// NormalizeValue returns a JSON-friendly comparable value. Numbers coming
// from JSON are float64; this keeps exports and compare behavior consistent.
func NormalizeValue(v any) any {
	switch value := v.(type) {
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case float32:
		return float64(value)
	case json.Number:
		if f, err := value.Float64(); err == nil {
			return f
		}
	}
	return v
}

func SortedEntityIDs(rows []RowDiff) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.EntityID)
	}
	sort.Strings(ids)
	return ids
}
