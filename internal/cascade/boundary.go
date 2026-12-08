package cascade

import (
	"fmt"
	"sort"
	"strings"
)

// BuildBoundary localizes the dependency footprint of an applied background
// change: the injected rules, the conflicts they enter, the competing rules and
// layers, and the elements/properties reached through matching and inheritance.
func BuildBoundary(scene *Scene, ev *BackgroundEvent, r *Report) *Boundary {
	b := &Boundary{
		EventID:    ev.ID,
		EventLabel: ev.Label,
		Title:      "后台变化依赖边界 · " + ev.Label,
	}

	bgSheet := "background:" + ev.ID
	parsedEV := ParseCSS(ev.CSS, bgSheet, "")
	rootRuleSet := map[string]bool{}
	eventProps := map[string]bool{}
	for _, rule := range parsedEV.Rules {
		if rule.AtRule != "" {
			continue
		}
		rootRuleSet[rule.ID] = true
		b.RootRuleIDs = appendUnique(b.RootRuleIDs, rule.ID)
		for _, d := range rule.Decls {
			eventProps[d.Property] = true
		}
	}

	traceIndex := map[string]*PropertyTrace{}
	for i := range r.Elements {
		er := &r.Elements[i]
		for j := range er.Properties {
			tr := &er.Properties[j]
			traceIndex[er.NodeID+"|"+tr.Property] = tr
		}
	}

	// Entry conflicts: conflicts tagged as background, plus conflicts on the
	// event target node for properties the event declares.
	entrySet := map[string]*Conflict{}
	allConflicts := append(append([]*Conflict{}, r.Conflicts...), r.Suppressed...)
	for _, cf := range allConflicts {
		if cf.Background {
			entrySet[cf.ID] = cf
			continue
		}
		if cf.NodeID == ev.TargetNodeID && eventProps[cf.Property] {
			entrySet[cf.ID] = cf
		}
	}
	for _, cf := range entrySet {
		b.EntryConflictIDs = append(b.EntryConflictIDs, cf.ID)
		b.ElementIDs = appendUnique(b.ElementIDs, cf.NodeID)
		b.PropertyNames = appendUnique(b.PropertyNames, cf.Property)
		for _, rid := range cf.ResourceIDs {
			b.ResourceIDs = appendUnique(b.ResourceIDs, rid)
		}
		for _, cand := range cf.Contenders {
			b.RuleIDs = appendUnique(b.RuleIDs, cand.RuleID)
			if cand.Layer != "" {
				b.LayerNames = appendUnique(b.LayerNames, cand.Layer)
			}
		}
		// Include every candidate in the full cascade group (not only reps).
		if tr := traceIndex[cf.NodeID+"|"+cf.Property]; tr != nil {
			for _, cand := range tr.Candidates {
				b.RuleIDs = appendUnique(b.RuleIDs, cand.RuleID)
				if cand.Layer != "" {
					b.LayerNames = appendUnique(b.LayerNames, cand.Layer)
				}
				for _, rid := range cand.GatedBy {
					b.ResourceIDs = appendUnique(b.ResourceIDs, rid)
				}
			}
		}
	}
	if ev.TargetNodeID != "" {
		b.ElementIDs = appendUnique(b.ElementIDs, ev.TargetNodeID)
	}
	for p := range eventProps {
		b.PropertyNames = appendUnique(b.PropertyNames, p)
	}
	for _, rid := range b.RootRuleIDs {
		b.RuleIDs = appendUnique(b.RuleIDs, rid)
	}

	// Inheritance expansion: if an event-declared property is inheritable, add
	// descendant nodes whose effective value arrives via inheritance.
	idx := BuildIndex(scene.DOM)
	for _, prop := range b.PropertyNames {
		if !inheritableProperties[prop] {
			continue
		}
		for _, eid := range append([]string{}, b.ElementIDs...) {
			n := idx.Nodes[eid]
			if n == nil {
				continue
			}
			var walk func(p *Node)
			walk = func(p *Node) {
				for _, ch := range p.Children {
					if tr := traceIndex[ch.ID+"|"+prop]; tr != nil && tr.Source == "inherit" {
						b.ElementIDs = appendUnique(b.ElementIDs, ch.ID)
						b.Edges = append(b.Edges, BoundaryEdge{
							From: "node:" + p.ID, To: "node:" + ch.ID, Kind: "inherits",
						})
					}
					walk(ch)
				}
			}
			walk(n)
		}
	}

	// Edges.
	for _, rid := range b.RootRuleIDs {
		b.Edges = append(b.Edges, BoundaryEdge{From: "event:" + ev.ID, To: "rule:" + rid, Kind: "injects"})
	}
	for _, cf := range entrySet {
		b.Edges = append(b.Edges, BoundaryEdge{From: "event:" + ev.ID, To: "conflict:" + cf.ID, Kind: "enters-conflict"})
		b.Edges = append(b.Edges, BoundaryEdge{From: "conflict:" + cf.ID, To: "node:" + cf.NodeID, Kind: "enters-conflict"})
		for _, cand := range cf.Contenders {
			b.Edges = append(b.Edges, BoundaryEdge{From: "rule:" + cand.RuleID, To: "node:" + cf.NodeID, Kind: "matches"})
			b.Edges = append(b.Edges, BoundaryEdge{From: "rule:" + cand.RuleID, To: "prop:" + cf.Property, Kind: "declares"})
			if cand.Layer != "" {
				b.Edges = append(b.Edges, BoundaryEdge{From: "layer:" + cand.Layer, To: "rule:" + cand.RuleID, Kind: "in-layer"})
			}
		}
	}
	for _, rid := range b.ResourceIDs {
		for _, cf := range entrySet {
			b.Edges = append(b.Edges, BoundaryEdge{From: "resource:" + rid, To: "conflict:" + cf.ID, Kind: "uses-resource"})
		}
	}

	sort.Strings(b.EntryConflictIDs)
	sort.Strings(b.RootRuleIDs)
	sort.Strings(b.RuleIDs)
	sort.Strings(b.ElementIDs)
	sort.Strings(b.PropertyNames)
	sort.Strings(b.ResourceIDs)
	sort.Strings(b.LayerNames)
	sort.SliceStable(b.Edges, func(i, j int) bool {
		if b.Edges[i].From != b.Edges[j].From {
			return b.Edges[i].From < b.Edges[j].From
		}
		return b.Edges[i].To < b.Edges[j].To
	})

	competitorRules := make([]string, 0, len(b.RuleIDs))
	for _, rid := range b.RuleIDs {
		if !rootRuleSet[rid] {
			competitorRules = append(competitorRules, rid)
		}
	}
	b.Tiers = []BoundaryTier{
		{Level: 0, Title: "后台变化来源", NodeIDs: []string{"event:" + ev.ID}},
		{Level: 1, Title: "注入规则（边界根）", NodeIDs: prefixAll("rule:", b.RootRuleIDs)},
		{Level: 2, Title: "进入的层叠冲突", NodeIDs: prefixAll("conflict:", b.EntryConflictIDs)},
		{Level: 3, Title: "直接受影响元素", NodeIDs: b.ElementIDs},
		{Level: 4, Title: "竞争规则 / 层 / 资源", NodeIDs: append(append(prefixAll("rule:", competitorRules), prefixAll("layer:", b.LayerNames)...), prefixAll("resource:", b.ResourceIDs)...)},
	}

	scope := "收敛在 " + strings.Join(displayNodeLabels(scene, b.ElementIDs), "、")
	if len(b.EntryConflictIDs) == 0 {
		scope = "未进入任何已有冲突，仅新增声明"
	}
	b.Summary = fmt.Sprintf(
		"后台事件「%s」注入 %d 条规则，进入 %d 个层叠冲突；依赖边界覆盖 %d 条规则、%d 个元素、%d 个属性（%s）。%s，未扩散到边界外的卡片子树。",
		ev.Label, len(b.RootRuleIDs), len(b.EntryConflictIDs), len(b.RuleIDs), len(b.ElementIDs),
		len(b.PropertyNames), strings.Join(b.PropertyNames, "、"), scope)
	return b
}

func prefixAll(prefix string, ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, prefix+id)
	}
	return out
}

func displayNodeLabels(scene *Scene, ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, NodeLabel(id))
	}
	return out
}
