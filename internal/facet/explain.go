package facet

import (
	"sort"
	"strconv"
	"strings"
)

// explainUnavailable determines why option opt currently has zero facet hits
// under otherConds (all active conditions outside opt's own facet). It returns
// structured blockers plus a Chinese reason that the renderer shows inline.
//
// A direct blocker is a single condition whose removal alone restores at least
// one candidate for the option. When no single condition is sufficient, a
// smallest joint removal set is found and reported as a group.
func explainUnavailable(snap *Snapshot, ll *LabelLookup, facet Facet, opt Option, otherConds []Condition) ([]BlockerView, string) {
	baseline := CountOption(snap, facet.Key, opt.Value, nil)
	if baseline == 0 {
		reason := "快照中该选项本身没有任何记录（上游未索引或该值未开放），因此当前命中数为 0。"
		if opt.SkipReason != "" {
			reason = opt.SkipReason
		}
		return []BlockerView{}, reason
	}

	type direct struct {
		cond     Condition
		restored int
	}
	var directBlockers []direct
	for _, c := range otherConds {
		restored := CountOption(snap, facet.Key, opt.Value, removeCondition(otherConds, c))
		if restored > 0 {
			directBlockers = append(directBlockers, direct{cond: c, restored: restored})
		}
	}
	sort.SliceStable(directBlockers, func(i, j int) bool {
		if directBlockers[i].restored != directBlockers[j].restored {
			return directBlockers[i].restored > directBlockers[j].restored
		}
		return conditionRank(snap, directBlockers[i].cond) < conditionRank(snap, directBlockers[j].cond)
	})

	if len(directBlockers) > 0 {
		blockers := make([]BlockerView, 0, len(directBlockers))
		parts := make([]string, 0, len(directBlockers))
		for _, d := range directBlockers {
			b := makeBlockerView(ll, d.cond, d.restored, false)
			blockers = append(blockers, b)
			parts = append(parts, b.Reason)
		}
		headline := "当前其他条件下该选项命中 0 条；" + parts[0]
		if len(parts) > 1 {
			headline += " 另有 " + strconv.Itoa(len(parts)-1) + " 个条件单独移除也可恢复部分候选（见阻断列表）。"
		}
		return blockers, headline
	}

	if joint := smallestJointRemoval(snap, facet.Key, opt.Value, otherConds); len(joint) > 0 {
		restored := CountOption(snap, facet.Key, opt.Value, dropConditions(otherConds, joint))
		blockers := make([]BlockerView, 0, len(joint))
		labels := make([]string, 0, len(joint))
		for _, c := range joint {
			b := makeBlockerView(ll, c, restored, true)
			blockers = append(blockers, b)
			labels = append(labels, c.Describe(ll))
		}
		reason := "当前条件组合共同压缩了该选项的候选：需要同时移除 " +
			strings.Join(labels, "、") + " 才能恢复候选（移除后可恢复 " +
			strconv.Itoa(restored) + " 条）。"
		return blockers, reason
	}

	return []BlockerView{}, "当前条件组合下该选项没有命中记录，且无法定位到单一阻断条件。"
}

func makeBlockerView(ll *LabelLookup, c Condition, restored int, joint bool) BlockerView {
	source := ll.Option[c.FacetKey][c.Value].Source
	reason := "移除条件「" + c.Describe(ll) + "」后，该选项可恢复 " +
		strconv.Itoa(restored) + " 条候选记录。"
	if joint {
		reason = "与组合中的其他条件一起移除后，该选项可恢复 " + strconv.Itoa(restored) + " 条候选。"
	}
	return BlockerView{
		FacetKey: c.FacetKey, FacetLabel: ll.facetLabel(c.FacetKey),
		Value: c.Value, ValueLabel: ll.valueLabel(c.FacetKey, c.Value),
		Mode: c.Mode, ModeLabel: modeLabel(c.Mode), RestoredCount: restored,
		Joint: joint, Reason: reason, Source: source,
	}
}

func removeCondition(conds []Condition, target Condition) []Condition {
	out := make([]Condition, 0, len(conds))
	for _, c := range conds {
		if c.Key() == target.Key() {
			continue
		}
		out = append(out, c)
	}
	return out
}

func dropConditions(conds []Condition, drop []Condition) []Condition {
	dropSet := map[string]bool{}
	for _, c := range drop {
		dropSet[c.Key()] = true
	}
	out := make([]Condition, 0, len(conds))
	for _, c := range conds {
		if !dropSet[c.Key()] {
			out = append(out, c)
		}
	}
	return out
}

// smallestJointRemoval searches subsets of conds in increasing size for the
// smallest removal set that restores at least one option candidate. Conds are
// few (active facet values), so brute force over 2^n with a small cap is fine.
func smallestJointRemoval(snap *Snapshot, facetKey, value string, conds []Condition) []Condition {
	n := len(conds)
	if n == 0 || n > 12 {
		return nil
	}
	for size := 1; size <= n; size++ {
		if subset, ok := findSubsetSize(snap, facetKey, value, conds, size); ok {
			return subset
		}
	}
	return nil
}

func findSubsetSize(snap *Snapshot, facetKey, value string, conds []Condition, size int) ([]Condition, bool) {
	indices := make([]int, size)
	var search func(start, depth int) ([]Condition, bool)
	search = func(start, depth int) ([]Condition, bool) {
		if depth == size {
			subset := make([]Condition, size)
			for i, idx := range indices {
				subset[i] = conds[idx]
			}
			if CountOption(snap, facetKey, value, dropConditions(conds, subset)) > 0 {
				return subset, true
			}
			return nil, false
		}
		for i := start; i < len(conds); i++ {
			indices[depth] = i
			if found, ok := search(i+1, depth+1); ok {
				return found, true
			}
		}
		return nil, false
	}
	return search(0, 0)
}

func conditionRank(snap *Snapshot, c Condition) int {
	for fi, f := range snap.Facets {
		if f.Key != c.FacetKey {
			continue
		}
		for oi, o := range f.Options {
			if o.Value == c.Value {
				return fi*100 + oi
			}
		}
	}
	return 1_000_000
}
