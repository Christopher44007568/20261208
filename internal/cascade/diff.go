package cascade

import "sort"

// DiffReports compares two reports and aggregates affected elements.
func DiffReports(before, after *Report) *Affected {
	beforeEls := map[string]ElementReport{}
	for _, e := range before.Elements {
		beforeEls[e.NodeID] = e
	}
	beforeConflictIDs := map[string]bool{}
	for _, c := range before.Conflicts {
		beforeConflictIDs[c.ID] = true
	}
	afterConflictIDs := map[string]bool{}
	for _, c := range after.Conflicts {
		afterConflictIDs[c.ID] = true
	}

	aff := &Affected{Basis: "baseline-seed", Elements: []AffectedElement{}}
	changedPropSet := map[string]bool{}

	for _, ae := range after.Elements {
		be, ok := beforeEls[ae.NodeID]
		if !ok {
			continue
		}
		beforeTraces := map[string]PropertyTrace{}
		for _, t := range be.Properties {
			beforeTraces[t.Property] = t
		}
		item := AffectedElement{NodeID: ae.NodeID, Label: ae.Label}
		for _, at := range ae.Properties {
			bt, exists := beforeTraces[at.Property]
			if !exists {
				continue
			}
			if normalizeValue(bt.Effective) != normalizeValue(at.Effective) {
				item.Changes = append(item.Changes, Change{
					Property: at.Property, Before: bt.Effective, After: at.Effective, Kind: "value",
				})
				changedPropSet[at.Property] = true
			}
		}
		for _, cid := range ae.ConflictIDs {
			if !beforeConflictIDs[cid] {
				item.AddedConflict = append(item.AddedConflict, cid)
			}
		}
		for _, cid := range be.ConflictIDs {
			if !afterConflictIDs[cid] {
				item.RemovedConflict = append(item.RemovedConflict, cid)
			}
		}
		if len(item.Changes) == 0 && len(item.AddedConflict) == 0 && len(item.RemovedConflict) == 0 {
			continue
		}
		aff.Elements = append(aff.Elements, item)
		aff.ElementIDs = append(aff.ElementIDs, item.NodeID)
		aff.TotalChanges += len(item.Changes) + len(item.AddedConflict) + len(item.RemovedConflict)
	}

	for id := range afterConflictIDs {
		if !beforeConflictIDs[id] {
			aff.AddedConflictIDs = append(aff.AddedConflictIDs, id)
		}
	}
	for id := range beforeConflictIDs {
		if !afterConflictIDs[id] {
			aff.RemovedConflictIDs = append(aff.RemovedConflictIDs, id)
		}
	}
	for p := range changedPropSet {
		aff.ChangedProperties = append(aff.ChangedProperties, p)
	}
	sort.Strings(aff.AddedConflictIDs)
	sort.Strings(aff.RemovedConflictIDs)
	sort.Strings(aff.ChangedProperties)
	sort.SliceStable(aff.Elements, func(i, j int) bool {
		ni := len(aff.Elements[i].Changes) + len(aff.Elements[i].AddedConflict) + len(aff.Elements[i].RemovedConflict)
		nj := len(aff.Elements[j].Changes) + len(aff.Elements[j].AddedConflict) + len(aff.Elements[j].RemovedConflict)
		if ni != nj {
			return ni > nj
		}
		return aff.Elements[i].NodeID < aff.Elements[j].NodeID
	})
	return aff
}

// Baseline runs the canonical seed analysis (original styles, default resources).
func Baseline(scene *Scene) *Report {
	return RunCore(scene, Input{CSS: scene.CSS, Sequence: 0})
}
