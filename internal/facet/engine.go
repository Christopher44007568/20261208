package facet

import (
	"fmt"
	"sort"
	"strings"
)

// Explore computes the complete render payload for a condition set against
// one snapshot. Result rows and all facet counts are derived from the same
// immutable snap value inside this single call.
func Explore(snap *Snapshot, raw []Condition) (*Payload, error) {
	if snap == nil {
		return nil, validationError("missing_snapshot", ErrUnknownSnapshot, "缺少快照：代理未加载任何分面快照。")
	}
	ll := NewLabelLookup(snap)
	conds, err := normalizeConditions(snap, raw)
	if err != nil {
		return nil, err
	}

	results := filterRecords(snap.Records, conds)
	order := make([]string, 0, len(results))
	for _, r := range results {
		order = append(order, r.ID)
	}

	facetViews := make([]FacetView, 0, len(snap.Facets))
	audit := make([]SkipItemView, 0)

	for _, facet := range snap.Facets {
		own := conditionsForFacet(conds, facet.Key)
		stateByValue := map[string]Mode{}
		for _, c := range own {
			stateByValue[c.Value] = c.Mode
		}
		other := conditionsExceptFacet(conds, facet.Key)

		view := FacetView{Key: facet.Key, Label: facet.Label, Description: facet.Description, ActiveCount: len(own)}
		for _, opt := range facet.Options {
			baseline := CountOption(snap, facet.Key, opt.Value, nil)
			count := CountOption(snap, facet.Key, opt.Value, other)
			state := "none"
			if mode, ok := stateByValue[opt.Value]; ok {
				state = string(mode)
			}
			ov := OptionView{
				Value: opt.Value, Label: opt.Label, Count: count, BaselineCount: baseline,
				State: state, Available: count > 0, Skipped: opt.Skipped,
				SkipReason: opt.SkipReason, Blockers: []BlockerView{}, Source: opt.Source,
			}
			if opt.Skipped {
				ov.Reason = opt.SkipReason
			} else if count == 0 {
				ov.Blockers, ov.Reason = explainUnavailable(snap, ll, facet, opt, other)
			}
			view.Options = append(view.Options, ov)

			if opt.Skipped {
				audit = append(audit, SkipItemView{
					Kind: SkipKindPayloadSkipped, FacetKey: facet.Key, FacetLabel: facet.Label,
					Value: opt.Value, ValueLabel: opt.Label, Selected: state != "none",
					Count: 0, Reason: opt.SkipReason, Source: opt.Source, Blockers: []BlockerView{},
				})
			} else if count == 0 {
				kind := SkipKindUnavailable
				if state != "none" {
					kind = SkipKindSelectedBlocked
				}
				audit = append(audit, SkipItemView{
					Kind: kind, FacetKey: facet.Key, FacetLabel: facet.Label,
					Value: opt.Value, ValueLabel: opt.Label, Selected: state != "none",
					Count: 0, Reason: ov.Reason, Source: opt.Source, Blockers: ov.Blockers,
				})
			}
		}
		facetViews = append(facetViews, view)
	}

	chips := make([]ChipView, 0, len(conds))
	for _, c := range conds {
		opt := ll.Option[c.FacetKey][c.Value]
		chips = append(chips, ChipView{
			FacetKey: c.FacetKey, FacetLabel: ll.facetLabel(c.FacetKey),
			Value: c.Value, ValueLabel: ll.valueLabel(c.FacetKey, c.Value),
			Mode: c.Mode, ModeLabel: modeLabel(c.Mode), Label: c.Describe(ll),
			Skipped: opt.Skipped, Source: opt.Source,
		})
	}

	return &Payload{
		OK: true,
		Snapshot: SnapshotView{
			ID: snap.ID, Version: snap.Version, BuiltAt: snap.BuiltAt, Note: snap.Note,
			Digest: snap.Digest, RecordCount: len(snap.Records), FacetCount: len(snap.Facets),
		},
		Conditions: conds, TotalCount: len(snap.Records), ResultCount: len(results),
		ResultOrder: order, Records: results, Facets: facetViews, ActiveChips: chips, SkipAudit: audit,
	}, nil
}

// CountOption counts records that carry facetKey=value and satisfy conds.
// When conds is nil the count is the unconstrained baseline for the option.
func CountOption(snap *Snapshot, facetKey, value string, conds []Condition) int {
	n := 0
	for _, r := range snap.Records {
		if !carriesValue(r, facetKey, value) {
			continue
		}
		if recordMatches(r, conds) {
			n++
		}
	}
	return n
}

func carriesValue(r Record, facetKey, value string) bool {
	for _, v := range r.Values[facetKey] {
		if v == value {
			return true
		}
	}
	return false
}

// filterRecords returns matching records in snapshot (stable rank) order.
func filterRecords(records []Record, conds []Condition) []Record {
	out := make([]Record, 0, len(records))
	for _, r := range records {
		if recordMatches(r, conds) {
			out = append(out, r)
		}
	}
	return out
}

// recordMatches implements AND across facets, OR among includes of one facet,
// and hard exclusion for every exclude condition.
func recordMatches(r Record, conds []Condition) bool {
	includes := map[string]map[string]bool{}
	excludes := map[string]map[string]bool{}
	for _, c := range conds {
		set := includes
		if c.Mode == ModeExclude {
			set = excludes
		}
		if set[c.FacetKey] == nil {
			set[c.FacetKey] = map[string]bool{}
		}
		set[c.FacetKey][c.Value] = true
	}
	for facetKey, wanted := range includes {
		matched := false
		for _, v := range r.Values[facetKey] {
			if wanted[v] {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	for facetKey, blocked := range excludes {
		for _, v := range r.Values[facetKey] {
			if blocked[v] {
				return false
			}
		}
	}
	return true
}

func conditionsForFacet(conds []Condition, facetKey string) []Condition {
	var out []Condition
	for _, c := range conds {
		if c.FacetKey == facetKey {
			out = append(out, c)
		}
	}
	return out
}

func conditionsExceptFacet(conds []Condition, facetKey string) []Condition {
	var out []Condition
	for _, c := range conds {
		if c.FacetKey != facetKey {
			out = append(out, c)
		}
	}
	return out
}

// normalizeConditions validates, de-duplicates and canonically orders the
// requested conditions using snapshot facet/option order.
func normalizeConditions(snap *Snapshot, raw []Condition) ([]Condition, error) {
	facetOrder := map[string]int{}
	optionOrder := map[string]map[string]int{}
	for fi, f := range snap.Facets {
		facetOrder[f.Key] = fi
		optionOrder[f.Key] = map[string]int{}
		for oi, o := range f.Options {
			optionOrder[f.Key][o.Value] = oi
		}
	}

	seen := map[string]bool{}
	modeByPair := map[string]Mode{}
	out := make([]Condition, 0, len(raw))
	for _, c := range raw {
		if !ValidMode(c.Mode) {
			return nil, conditionError("invalid_mode", ErrInvalidMode,
				fmt.Sprintf("条件模式无效：%q（仅支持 include 包含 / exclude 排除）。", string(c.Mode)), &c)
		}
		fi, ok := facetOrder[c.FacetKey]
		if !ok {
			keys := make([]string, 0, len(snap.Facets))
			for _, f := range snap.Facets {
				keys = append(keys, f.Label+"("+f.Key+")")
			}
			return nil, conditionError("unknown_facet", ErrUnknownFacet,
				fmt.Sprintf("未知分面「%s」。本快照可用分面：%s。", c.FacetKey, strings.Join(keys, "、")), &c)
		}
		oi, ok := optionOrder[c.FacetKey][c.Value]
		if !ok {
			labels := make([]string, 0, len(snap.Facets[fi].Options))
			for _, o := range snap.Facets[fi].Options {
				labels = append(labels, o.Label+"("+o.Value+")")
			}
			return nil, conditionError("unknown_facet_value", ErrUnknownFacetValue,
				fmt.Sprintf("分面「%s」中不存在选项值「%s」。可用选项：%s。",
					snap.Facets[fi].Label, c.Value, strings.Join(labels, "、")), &c)
		}
		pair := c.FacetKey + "|" + c.Value
		if prev, dup := modeByPair[pair]; dup && prev != c.Mode {
			return nil, conditionError("conflicting_condition", ErrConflictingCondition,
				fmt.Sprintf("选项「%s · %s」不能同时设置为包含和排除，请先移除其中一个条件。",
					snap.Facets[fi].Label, snap.Facets[fi].Options[oi].Label), &c)
		}
		modeByPair[pair] = c.Mode
		if seen[c.Key()] {
			continue
		}
		seen[c.Key()] = true
		out = append(out, c)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if facetOrder[a.FacetKey] != facetOrder[b.FacetKey] {
			return facetOrder[a.FacetKey] < facetOrder[b.FacetKey]
		}
		if optionOrder[a.FacetKey][a.Value] != optionOrder[b.FacetKey][b.Value] {
			return optionOrder[a.FacetKey][a.Value] < optionOrder[b.FacetKey][b.Value]
		}
		if a.Mode != b.Mode {
			return a.Mode == ModeInclude
		}
		return false
	})
	return out, nil
}
