package snapshot

import "testing"

func entity(id string, fields map[string]any) Entity {
	return Entity{ID: id, Fields: fields}
}

func TestReorderIsMovedNotRewritten(t *testing.T) {
	base := Snapshot{Name: "base", Entities: []Entity{
		entity("a", map[string]any{"name": "Alpha"}),
		entity("b", map[string]any{"name": "Bravo"}),
		entity("c", map[string]any{"name": "Charlie"}),
	}}
	head := Snapshot{Name: "head", Entities: []Entity{
		base.Entities[2],
		base.Entities[0],
		base.Entities[1],
	}}

	diff := Compare(base, head)

	if diff.Added != 0 || diff.Deleted != 0 || diff.Changed != 0 {
		t.Fatalf("pure reorder misclassified: added=%d deleted=%d changed=%d",
			diff.Added, diff.Deleted, diff.Changed)
	}
	if diff.Moved != 3 {
		t.Fatalf("expected 3 moved rows, got %d", diff.Moved)
	}

	byID := indexEntries(diff.Entries)
	if byID["a"].Kind != KindMoved || !byID["a"].Moved {
		t.Fatalf("entity a should be kind moved, got %+v", byID["a"])
	}
	if byID["a"].BaseIndex != 0 || byID["a"].HeadIndex != 1 {
		t.Fatalf("entity a indices wrong: %+v", byID["a"])
	}
	if byID["c"].BaseIndex != 2 || byID["c"].HeadIndex != 0 {
		t.Fatalf("entity c indices wrong: %+v", byID["c"])
	}
}

func TestFieldLevelValueChanges(t *testing.T) {
	base := Snapshot{Entities: []Entity{
		entity("a", map[string]any{"name": "Alpha", "role": "admin", "level": 1}),
		entity("b", map[string]any{"name": "Bravo", "role": "user"}),
	}}
	head := Snapshot{Entities: []Entity{
		entity("a", map[string]any{"name": "Alpha", "role": "owner", "level": 1}),
		entity("b", map[string]any{"name": "Bravo", "role": "user", "team": "core"}),
	}}

	diff := Compare(base, head)
	if diff.Changed != 2 || diff.Moved != 0 || diff.Added != 0 || diff.Deleted != 0 {
		t.Fatalf("unexpected counters: %+v", diff)
	}

	byID := indexEntries(diff.Entries)
	entryA := byID["a"]
	if len(entryA.Fields) != 1 || entryA.Fields[0].Field != "role" {
		t.Fatalf("entity a should report only role change, got %+v", entryA.Fields)
	}
	if entryA.Fields[0].Base != "admin" || entryA.Fields[0].Head != "owner" {
		t.Fatalf("role change values wrong: %+v", entryA.Fields[0])
	}

	entryB := byID["b"]
	if len(entryB.Fields) != 1 || entryB.Fields[0].Field != "team" {
		t.Fatalf("entity b should report added team field, got %+v", entryB.Fields)
	}
}

func TestMovedAndChangedCountedSeparately(t *testing.T) {
	base := Snapshot{Entities: []Entity{
		entity("a", map[string]any{"v": 1}),
		entity("b", map[string]any{"v": 2}),
	}}
	head := Snapshot{Entities: []Entity{
		entity("b", map[string]any{"v": 20}),
		entity("a", map[string]any{"v": 1}),
	}}

	diff := Compare(base, head)
	if diff.Moved != 2 {
		t.Fatalf("expected 2 moved, got %d", diff.Moved)
	}
	if diff.Changed != 1 {
		t.Fatalf("expected 1 changed, got %d", diff.Changed)
	}
	byID := indexEntries(diff.Entries)
	if byID["b"].Kind != KindChanged || !byID["b"].Moved {
		t.Fatalf("b should be changed+moved, got %+v", byID["b"])
	}
}

func TestAddedDeletedAndUnchanged(t *testing.T) {
	base := Snapshot{Entities: []Entity{
		entity("keep", map[string]any{"v": 1}),
		entity("gone", map[string]any{"v": 2}),
	}}
	head := Snapshot{Entities: []Entity{
		entity("keep", map[string]any{"v": 1}),
		entity("new", map[string]any{"v": 3}),
	}}

	diff := Compare(base, head)
	if diff.Added != 1 || diff.Deleted != 1 || diff.Unchanged != 1 {
		t.Fatalf("unexpected counters: %+v", diff)
	}
	byID := indexEntries(diff.Entries)
	if byID["new"].Kind != KindAdded || byID["new"].BaseIndex != -1 {
		t.Fatalf("new entity classification wrong: %+v", byID["new"])
	}
	if byID["gone"].Kind != KindDeleted || byID["gone"].HeadIndex != -1 {
		t.Fatalf("deleted entity classification wrong: %+v", byID["gone"])
	}
	if byID["keep"].Kind != KindUnchanged {
		t.Fatalf("keep entity should be unchanged: %+v", byID["keep"])
	}

	// Deleted rows follow head-ordered entries.
	if diff.Entries[len(diff.Entries)-1].ID != "gone" {
		t.Fatalf("deleted entry should be last, got %s", diff.Entries[len(diff.Entries)-1].ID)
	}
}

func indexEntries(entries []DiffEntry) map[string]DiffEntry {
	out := make(map[string]DiffEntry, len(entries))
	for _, entry := range entries {
		out[entry.ID] = entry
	}
	return out
}
