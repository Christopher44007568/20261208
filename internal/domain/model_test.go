package domain

import (
	"testing"
)

func TestDefaultDatasetHasStableEntityTransitions(t *testing.T) {
	ds, err := DefaultDataset()
	if err != nil {
		t.Fatal(err)
	}
	cmp, err := ds.Compare("v2", "v3")
	if err != nil {
		t.Fatal(err)
	}
	if cmp.Left.ID != "v2" || cmp.Right.ID != "v3" {
		t.Fatalf("unexpected sources: %s %s", cmp.Left.ID, cmp.Right.ID)
	}
	rows := map[string]RowDiff{}
	for _, row := range cmp.Rows {
		rows[row.EntityID] = row
	}
	if rows["E-1002"].LeftPresent != true || rows["E-1002"].RightPresent != true {
		t.Fatal("E-1002 should exist on both sides")
	}
	if rows["E-1002"].Changed == 0 {
		t.Fatal("E-1002 should carry changed cells")
	}
	if rows["E-1005"].LeftPresent != true || rows["E-1005"].RightPresent {
		t.Fatal("E-1005 should only exist on the left")
	}
	if rows["E-1013"].LeftPresent || !rows["E-1013"].RightPresent {
		t.Fatal("E-1013 should only exist on the right")
	}
}

func TestCompareMapsRowsByEntityIDNotPosition(t *testing.T) {
	ds, err := DefaultDataset()
	if err != nil {
		t.Fatal(err)
	}
	one, err := ds.Compare("v1", "v2")
	if err != nil {
		t.Fatal(err)
	}
	two, err := ds.Compare("v2", "v3")
	if err != nil {
		t.Fatal(err)
	}
	// The two comparisons have different row orders because E-1006 disappears.
	// The same selected entity must still resolve to its own row.
	var e1005V1V2 *RowDiff
	for i := range one.Rows {
		if one.Rows[i].EntityID == "E-1005" {
			e1005V1V2 = &one.Rows[i]
		}
	}
	var e1005V2V3 *RowDiff
	for i := range two.Rows {
		if two.Rows[i].EntityID == "E-1005" {
			e1005V2V3 = &two.Rows[i]
		}
	}
	if e1005V1V2 == nil || e1005V2V3 == nil {
		t.Fatal("E-1005 should be present in both comparisons")
	}
	if e1005V1V2.Label != e1005V2V3.Label {
		t.Fatalf("entity label changed unexpectedly: %q vs %q", e1005V1V2.Label, e1005V2V3.Label)
	}
	if two.Rows[0].EntityID != "E-1001" {
		t.Fatalf("expected first row by stable order, got %s", two.Rows[0].EntityID)
	}
}

func TestCompareRecordsBothValuesForChangedCell(t *testing.T) {
	ds, err := DefaultDataset()
	if err != nil {
		t.Fatal(err)
	}
	cmp, err := ds.Compare("v3", "v4")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range cmp.Rows {
		if row.EntityID != "E-1002" {
			continue
		}
		for _, cell := range row.Cells {
			if cell.ColumnKey != "amount" {
				continue
			}
			if cell.Status != StatusChanged {
				t.Fatalf("amount should be changed, got %s", cell.Status)
			}
			if cell.Left != float64(68000) || cell.Right != float64(72000) {
				t.Fatalf("both source values must be retained: %#v %#v", cell.Left, cell.Right)
			}
			return
		}
	}
	t.Fatal("missing E-1002 amount cell")
}

func TestUnknownVersionIsRejected(t *testing.T) {
	ds, err := DefaultDataset()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ds.Compare("v1", "missing"); err == nil {
		t.Fatal("expected unknown version error")
	}
	if _, err := ds.Compare("v1", "v1"); err == nil {
		t.Fatal("expected same-version error")
	}
}
