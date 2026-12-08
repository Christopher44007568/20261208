package cascade

import (
	"fmt"
	"sort"
	"strings"
)

var propertyOrder = map[string]int{
	"display": 1, "position": 2, "color": 3, "background": 4,
	"background-color": 5, "background-image": 6,
	"font-family": 10, "font-size": 11, "font-weight": 12, "font-style": 13,
	"line-height": 14, "letter-spacing": 15, "text-align": 16,
	"margin": 20, "padding": 21, "border-radius": 22, "border": 23,
	"box-shadow": 24, "opacity": 25, "width": 30, "height": 31,
}

func sortProps(props []string) {
	sort.SliceStable(props, func(i, j int) bool {
		oi, oki := propertyOrder[props[i]]
		oj, okj := propertyOrder[props[j]]
		if !oki {
			oi = 100
		}
		if !okj {
			oj = 100
		}
		if oi != oj {
			return oi < oj
		}
		return props[i] < props[j]
	})
}

func propSetForNode(nodeID string, byNodeProp map[string][]*Candidate) []string {
	set := map[string]bool{}
	prefix := nodeID + "|"
	for key := range byNodeProp {
		if strings.HasPrefix(key, prefix) {
			set[strings.TrimPrefix(key, prefix)] = true
		}
	}
	props := make([]string, 0, len(set))
	for p := range set {
		props = append(props, p)
	}
	sortProps(props)
	return props
}

func selectorPath(n *Node, idx *DOMIndex) string {
	var parts []string
	for cur := n; cur != nil; cur = idx.Parent[cur.ID] {
		seg := strings.ToLower(cur.Tag)
		if id := cur.Attrs["id"]; id != "" {
			seg += "#" + id
		}
		for _, c := range strings.Fields(cur.Attrs["class"]) {
			seg += "." + c
		}
		parts = append([]string{seg}, parts...)
	}
	return strings.Join(parts, " > ")
}

func buildElementReports(scene *Scene, nodes []*Node, idx *DOMIndex,
	byNodeProp map[string][]*Candidate, hidden map[string]string) []ElementReport {
	reports := make([]ElementReport, 0, len(nodes))
	for _, n := range nodes {
		props := propSetForNode(n.ID, byNodeProp)
		// Add inheritable properties that resolve via ancestors.
		extra := map[string]bool{}
		for _, p := range props {
			if inheritableProperties[p] {
				extra[p] = true
			}
		}
		for prop := range inheritableProperties {
			if _, direct := byNodeProp[n.ID+"|"+prop]; direct {
				continue
			}
			if chain := buildInheritance(n, prop, idx, byNodeProp); chain != nil {
				extra[prop] = true
			}
		}
		allProps := make([]string, 0, len(extra)+len(props))
		allProps = append(allProps, props...)
		for p := range extra {
			if _, ok := byNodeProp[n.ID+"|"+p]; !ok {
				allProps = append(allProps, p)
			}
		}
		sortProps(allProps)

		er := ElementReport{
			NodeID:       n.ID,
			Tag:          strings.ToLower(n.Tag),
			Label:        NodeLabel(n.ID),
			SelectorPath: selectorPath(n, idx),
			Visible:      hidden[n.ID] == "",
			HiddenReason: hidden[n.ID],
			Properties:   []PropertyTrace{},
		}
		for _, prop := range allProps {
			trace := buildTrace(n, prop, idx, byNodeProp)
			if trace != nil {
				er.Properties = append(er.Properties, *trace)
			}
		}
		reports = append(reports, er)
	}
	return reports
}

func buildTrace(n *Node, prop string, idx *DOMIndex, byNodeProp map[string][]*Candidate) *PropertyTrace {
	group := byNodeProp[n.ID+"|"+prop]
	if len(group) > 0 {
		winner := group[0]
		return &PropertyTrace{
			Property:   prop,
			Effective:  winner.Value,
			Source:     "rule",
			Winner:     winner,
			Candidates: group,
			Gated:      winner.Gated,
		}
	}
	if inheritableProperties[prop] {
		chain := buildInheritance(n, prop, idx, byNodeProp)
		if chain != nil {
			return &PropertyTrace{
				Property:    prop,
				Effective:   chain.Value,
				Source:      "inherit",
				Inheritance: chain,
			}
		}
	}
	return nil
}

func buildInheritance(n *Node, prop string, idx *DOMIndex,
	byNodeProp map[string][]*Candidate) *InheritanceChain {
	var declNode *Node
	var winner *Candidate
	for a := idx.Parent[n.ID]; a != nil; a = idx.Parent[a.ID] {
		if g := byNodeProp[a.ID+"|"+prop]; len(g) > 0 {
			declNode = a
			winner = g[0]
			break
		}
	}
	if declNode == nil || winner == nil {
		return nil
	}
	path := []*Node{n}
	for cur := n; cur.ID != declNode.ID; {
		p := idx.Parent[cur.ID]
		if p == nil {
			break
		}
		path = append(path, p)
		cur = p
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	chain := make([]InheritanceStep, 0, len(path))
	for i, pn := range path {
		step := InheritanceStep{
			NodeID: pn.ID, Tag: strings.ToLower(pn.Tag),
			Label: NodeLabel(pn.ID), Value: winner.Value,
		}
		if i == 0 {
			step.RuleID = winner.RuleID
			step.Selector = winner.Selector
		}
		chain = append(chain, step)
	}
	wcopy := *winner
	return &InheritanceChain{
		FromNodeID:    declNode.ID,
		FromLabel:     NodeLabel(declNode.ID),
		Property:      prop,
		Value:         winner.Value,
		DeclaringRule: &wcopy,
		Chain:         chain,
	}
}

// distinctReps returns the highest-ranked candidate for each distinct value,
// preserving rank order.
func distinctReps(group []*Candidate) []*Candidate {
	var reps []*Candidate
	seen := map[string]bool{}
	for _, c := range group {
		key := normalizeValue(c.Value)
		if seen[key] {
			continue
		}
		seen[key] = true
		reps = append(reps, c)
	}
	return reps
}

func buildConflicts(scene *Scene, nodes []*Node, byNodeProp map[string][]*Candidate,
	hidden map[string]string, resources []Resource, bg *BackgroundEvent) ([]*Conflict, []*Conflict, []SkippedItem) {
	active := []*Conflict{}
	suppressed := []*Conflict{}
	hiddenAgg := map[string]*SkippedItem{}
	var hiddenOrder []string

	for _, n := range nodes {
		props := propSetForNode(n.ID, byNodeProp)
		for _, prop := range props {
			group := byNodeProp[n.ID+"|"+prop]
			if len(group) < 2 {
				continue
			}
			reps := distinctReps(group)
			if len(reps) < 2 {
				continue
			}
			cf := makeConflict(n, prop, group, reps, resources, bg)
			if reason, isHidden := hidden[n.ID]; isHidden {
				item, ok := hiddenAgg[n.ID]
				if !ok {
					item = &SkippedItem{
						Kind: "hidden-element", NodeID: n.ID, NodeLabel: NodeLabel(n.ID),
						Reason: reason,
					}
					hiddenAgg[n.ID] = item
					hiddenOrder = append(hiddenOrder, n.ID)
				}
				item.ConflictIDs = append(item.ConflictIDs, cf.ID)
				item.Count = len(item.ConflictIDs)
				continue
			}
			if cf.Suppressed {
				suppressed = append(suppressed, cf)
			} else {
				active = append(active, cf)
			}
		}
	}
	skipped := make([]SkippedItem, 0, len(hiddenOrder)+len(resources))
	for _, id := range hiddenOrder {
		skipped = append(skipped, *hiddenAgg[id])
	}
	for _, r := range resources {
		if r.Kind == "component" && !r.Loaded {
			sheetRules := 0
			for _, s := range scene.Sheets {
				if s.ResourceID == r.ID {
					sheetRules = len(ParseCSS(s.Source, s.ID, s.ResourceID).Rules)
				}
			}
			skipped = append(skipped, SkippedItem{
				Kind:   "unloaded-component",
				Reason: fmt.Sprintf("组件资源「%s」未加载：其样式表 %d 条规则未参与分析，不产生组件冲突虚报", r.Label, sheetRules),
				Count:  sheetRules,
			})
		}
	}
	sortConflicts(active)
	sortConflicts(suppressed)
	return active, suppressed, skipped
}

func sortConflicts(cs []*Conflict) {
	sevRank := map[string]int{"high": 0, "medium": 1, "low": 2, "info": 3}
	sort.SliceStable(cs, func(i, j int) bool {
		if sevRank[cs[i].Severity] != sevRank[cs[j].Severity] {
			return sevRank[cs[i].Severity] < sevRank[cs[j].Severity]
		}
		if cs[i].NodeID != cs[j].NodeID {
			return cs[i].NodeID < cs[j].NodeID
		}
		return cs[i].Property < cs[j].Property
	})
}

func makeConflict(n *Node, prop string, group, reps []*Candidate,
	resources []Resource, bg *BackgroundEvent) *Conflict {
	winner := group[0]
	var loser *Candidate
	for _, r := range reps[1:] {
		if normalizeValue(r.Value) != normalizeValue(winner.Value) {
			loser = r
			break
		}
	}
	if loser == nil && len(reps) > 1 {
		loser = reps[1]
	}
	axis, axisLabel, axisDetail := attributeAxis(winner, loser)

	cf := &Conflict{
		ID:         "cf-" + n.ID + "-" + prop,
		NodeID:     n.ID,
		NodeLabel:  NodeLabel(n.ID),
		Property:   prop,
		Axis:       axis,
		AxisLabel:  axisLabel,
		Winner:     winner,
		Contenders: reps,
		Severity:   "medium",
		Title:      fmt.Sprintf("%s · %s 有 %d 种取值对决", NodeLabel(n.ID), prop, len(reps)),
		Description: fmt.Sprintf("胜出：%s（%s%s）= %s；%s",
			winner.Selector, winner.SpecificityText, layerTag(winner), winner.Value, axisDetail),
	}
	for _, r := range reps {
		if r.RuleID != winner.RuleID {
			cf.LoserRuleIDs = appendUnique(cf.LoserRuleIDs, r.RuleID)
		}
	}

	gatedResources := map[string]bool{}
	for _, c := range group {
		for _, rid := range c.GatedBy {
			gatedResources[rid] = true
		}
	}
	for rid := range gatedResources {
		cf.ResourceIDs = append(cf.ResourceIDs, rid)
	}
	if winner.Gated || anyGated(reps) {
		cf.Suppressed = true
		cf.Severity = "info"
		labels := resourceLabels(resources, cf.ResourceIDs)
		cf.SuppressReason = fmt.Sprintf("对决引用了未加载资源（%s），真实渲染无法复现，已抑制为资源待处理而非冲突", strings.Join(labels, "、"))
	} else {
		switch axis {
		case "important":
			cf.Severity = "high"
		case "layer":
			if winner.Layer == "" || loser != nil && loser.Layer != "" && winner.LayerIndex > loser.LayerIndex && !winner.Important {
				cf.Severity = "high"
			} else {
				cf.Severity = "medium"
			}
		case "specificity":
			cf.Severity = "medium"
		default:
			cf.Severity = "low"
		}
	}

	if bg != nil {
		bgSheet := "background:" + bg.ID
		for _, c := range group {
			if c.StylesheetID == bgSheet {
				cf.Background = true
				cf.EventID = bg.ID
				break
			}
		}
		if n.ID == bg.TargetNodeID {
			for _, d := range ParseCSS(bg.CSS, bgSheet, "").Rules {
				for _, decl := range d.Decls {
					if decl.Property == prop {
						cf.Background = true
						cf.EventID = bg.ID
					}
				}
			}
		}
	}
	return cf
}

func anyGated(cs []*Candidate) bool {
	for _, c := range cs {
		if c.Gated {
			return true
		}
	}
	return false
}

func resourceLabels(rs []Resource, ids []string) []string {
	var out []string
	for _, id := range ids {
		for _, r := range rs {
			if r.ID == id {
				out = append(out, r.Label)
			}
		}
	}
	return out
}

func layerTag(c *Candidate) string {
	if c.Origin == "inline" {
		return " · inline"
	}
	if c.Layer == "" {
		return " · 未分层"
	}
	return " · 层 " + c.Layer
}

// attributeAxis decides which cascade dimension separates the winner from the
// strongest competing value.
func attributeAxis(w, l *Candidate) (axis, label, detail string) {
	if l == nil {
		return "order", "源码顺序", "无更强对手，按唯一最高排序胜出"
	}
	dw, dl := rankDimensions(w), rankDimensions(l)
	if dw[0] != dl[0] {
		if w.Important {
			return "important", "!important 优先级", "胜出声明带 !important，重要作者声明优先于普通声明"
		}
		return "important", "!important 优先级", "对手声明带 !important"
	}
	if dw[1] != dl[1] {
		switch {
		case w.Layer == "" && l.Layer != "" && !w.Important:
			return "layer", "层叠层 · 未分层优先",
				fmt.Sprintf("胜出规则未分层；普通声明中未分层样式优先于分层（%s）样式", l.Layer)
		case w.Layer != "" && l.Layer == "" && w.Important:
			return "layer", "层叠层 · important 反转",
				"important 声明的层顺序反转：分层 important 优先于未分层 important"
		case w.Layer != "" && l.Layer != "":
			if w.Important {
				return "layer", "层叠层顺序（important 反转）",
					fmt.Sprintf("important 下早声明的层优先：%s（#%d）先于 %s（#%d）", w.Layer, w.LayerIndex, l.Layer, l.LayerIndex)
			}
			return "layer", "层叠层顺序",
				fmt.Sprintf("普通声明按层声明顺序胜出：%s（第 %d 层）晚于 %s（第 %d 层）", w.Layer, w.LayerIndex+1, l.Layer, l.LayerIndex+1)
		default:
			return "layer", "层叠层", "层叠层排序差异决定胜负"
		}
	}
	if w.Specificity.Compare(l.Specificity) != 0 {
		return "specificity", "选择器优先级",
			fmt.Sprintf("同层同重要级下比特异性：%s（%s）高于 %s（%s）", w.Selector, w.SpecificityText, l.Selector, l.SpecificityText)
	}
	return "order", "源码顺序",
		fmt.Sprintf("选择器优先级与层完全相同，后出现的声明（第 %d 序位）覆盖先出现的（第 %d 序位）", w.SourceOrder, l.SourceOrder)
}
