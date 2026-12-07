package snapshot

import (
	"reflect"
	"sort"
)

// Compare builds a field-level diff between two snapshots. Entities are
// aligned by their stable ID rather than by array position: a reordered row
// therefore reports as moved (and/or changed), never as a delete plus an add.
//
// Moved and value-change statistics are counted independently, so one entity
// that was both relocated and edited increments both counters.
func Compare(base, head Snapshot) Diff {
	diff := Diff{BaseName: base.Name, HeadName: head.Name}

	baseByID := make(map[string]int, len(base.Entities))
	for idx, entity := range base.Entities {
		if _, exists := baseByID[entity.ID]; !exists {
			baseByID[entity.ID] = idx
		}
	}

	matched := make(map[string]bool)

	for headIdx, headEntity := range head.Entities {
		baseIdx, ok := baseByID[headEntity.ID]
		if !ok {
			headCopy := headEntity
			diff.Entries = append(diff.Entries, DiffEntry{
				Kind:      KindAdded,
				ID:        headEntity.ID,
				BaseIndex: -1,
				HeadIndex: headIdx,
				Head:      &headCopy,
			})
			diff.Added++
			continue
		}

		matched[headEntity.ID] = true
		baseEntity := base.Entities[baseIdx]
		fieldChanges := compareFields(baseEntity.Fields, headEntity.Fields)
		moved := baseIdx != headIdx

		kind := KindUnchanged
		if len(fieldChanges) > 0 {
			kind = KindChanged
			diff.Changed++
		}
		if moved {
			if kind == KindUnchanged {
				kind = KindMoved
			}
			diff.Moved++
		}
		if kind == KindUnchanged {
			diff.Unchanged++
		}

		baseCopy, headCopy := baseEntity, headEntity
		diff.Entries = append(diff.Entries, DiffEntry{
			Kind:      kind,
			ID:        headEntity.ID,
			BaseIndex: baseIdx,
			HeadIndex: headIdx,
			Moved:     moved,
			Base:      &baseCopy,
			Head:      &headCopy,
			Fields:    fieldChanges,
		})
	}

	for baseIdx, baseEntity := range base.Entities {
		if matched[baseEntity.ID] {
			continue
		}
		baseCopy := baseEntity
		diff.Entries = append(diff.Entries, DiffEntry{
			Kind:      KindDeleted,
			ID:        baseEntity.ID,
			BaseIndex: baseIdx,
			HeadIndex: -1,
			Base:      &baseCopy,
		})
		diff.Deleted++
	}

	return diff
}

// compareFields returns the union of field names for an aligned entity pair,
// keeping only the fields whose values differ. Field names are sorted so the
// diff output is deterministic.
func compareFields(baseFields, headFields map[string]any) []FieldChange {
	names := make(map[string]struct{}, len(baseFields)+len(headFields))
	for name := range baseFields {
		names[name] = struct{}{}
	}
	for name := range headFields {
		names[name] = struct{}{}
	}

	ordered := make([]string, 0, len(names))
	for name := range names {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)

	changes := make([]FieldChange, 0)
	for _, name := range ordered {
		baseValue, baseOK := baseFields[name]
		headValue, headOK := headFields[name]
		if baseOK == headOK && reflect.DeepEqual(baseValue, headValue) {
			continue
		}
		changes = append(changes, FieldChange{
			Field: name,
			Base:  baseValue,
			Head:  headValue,
		})
	}
	return changes
}
