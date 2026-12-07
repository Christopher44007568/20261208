package mapping

// AffectedField is one row of the pre-apply impact list.
type AffectedField struct {
	LeafID      string `json:"leafId"`
	LeafLabel   string `json:"leafLabel"`
	GroupPath   string `json:"groupPath"`
	TargetID    string `json:"targetId,omitempty"`
	TargetLabel string `json:"targetLabel,omitempty"`
	SourceType  string `json:"sourceType"`
	TargetType  string `json:"targetType,omitempty"`
	Compatible  bool   `json:"compatible"`
}

// Report is the result of validating a candidate binding set.
type Report struct {
	Conflicts      []Conflict      `json:"conflicts"`
	CanApply       bool            `json:"canApply"`
	AffectedFields []AffectedField `json:"affectedFields"`
	Summary        ReportSummary   `json:"summary"`
}

// ReportSummary holds per-kind conflict counts for the workbench tabs.
type ReportSummary struct {
	DuplicateTargets int `json:"duplicateTargets"`
	MissingFields    int `json:"missingFields"`
	TypeConflicts    int `json:"typeConflicts"`
}

// compatible reports whether a source leaf type can feed a target type.
// String targets accept any scalar; every other target requires an exact type
// match so that silent coercion cannot corrupt imported data.
func compatible(sourceType, targetType string) bool {
	if sourceType == targetType {
		return true
	}
	return targetType == "string"
}

// Detect validates bindings against the header tree and target schema.
// It never mutates its inputs and never reads UI position; everything is
// resolved through stable leaf/target identities.
func Detect(tree []HeaderNode, targets []TargetField, bindings []Binding) Report {
	leafByID := map[string]HeaderNode{}
	for _, leaf := range Leaves(tree) {
		leafByID[leaf.ID] = leaf
	}
	targetByID := map[string]TargetField{}
	for _, t := range targets {
		targetByID[t.ID] = t
	}

	rep := Report{Conflicts: []Conflict{}, AffectedFields: []AffectedField{}}
	boundTargets := map[string][]string{}

	for _, b := range bindings {
		leaf, okLeaf := leafByID[b.LeafID]
		target, okTarget := targetByID[b.TargetID]
		if !okLeaf || !okTarget {
			continue // dangling bindings are rejected at the service boundary
		}
		boundTargets[b.TargetID] = append(boundTargets[b.TargetID], b.LeafID)

		ok := compatible(leaf.Leaf.SourceType, target.Type)
		rep.AffectedFields = append(rep.AffectedFields, AffectedField{
			LeafID:      leaf.ID,
			LeafLabel:   leaf.Label,
			GroupPath:   leaf.Leaf.Path,
			TargetID:    target.ID,
			TargetLabel: target.Label,
			SourceType:  leaf.Leaf.SourceType,
			TargetType:  target.Type,
			Compatible:  ok,
		})
		if !ok {
			rep.Conflicts = append(rep.Conflicts, Conflict{
				Kind:     KindType,
				Severity: SeverityError,
				Message:  "字段「" + leaf.Label + "」类型 " + leaf.Leaf.SourceType + " 与目标「" + target.Label + "」类型 " + target.Type + " 不兼容",
				LeafIDs:  []string{leaf.ID},
				TargetID: target.ID,
				Expected: target.Type,
				Actual:   leaf.Leaf.SourceType,
			})
			rep.Summary.TypeConflicts++
		}
	}

	for targetID, leafIDs := range boundTargets {
		if len(leafIDs) > 1 {
			target := targetByID[targetID]
			rep.Conflicts = append(rep.Conflicts, Conflict{
				Kind:     KindDuplicate,
				Severity: SeverityError,
				Message:  "目标字段「" + target.Label + "」被多个表头重复映射",
				LeafIDs:  append([]string(nil), leafIDs...),
				TargetID: targetID,
			})
			rep.Summary.DuplicateTargets++
		}
	}

	for _, target := range targets {
		if !target.Required {
			continue
		}
		if _, ok := boundTargets[target.ID]; !ok {
			rep.Conflicts = append(rep.Conflicts, Conflict{
				Kind:     KindMissing,
				Severity: SeverityError,
				Message:  "必填目标字段「" + target.Label + "」缺少映射",
				TargetID: target.ID,
			})
			rep.Summary.MissingFields++
			rep.AffectedFields = append(rep.AffectedFields, AffectedField{
				TargetID:    target.ID,
				TargetLabel: target.Label,
				TargetType:  target.Type,
				Compatible:  false,
			})
		}
	}

	rep.CanApply = rep.Summary.DuplicateTargets == 0 &&
		rep.Summary.MissingFields == 0 &&
		rep.Summary.TypeConflicts == 0
	return rep
}
