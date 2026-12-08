package cascade

import (
	"sort"
	"strings"
	"time"
)

// RunCore executes the cascade analysis without affected-diff decoration.
func RunCore(scene *Scene, in Input) *Report {
	t0 := time.Now()
	phase := func() time.Duration { return time.Since(t0) }

	resources := effectiveResources(scene, in.Resources)
	resByID := map[string]Resource{}
	for _, r := range resources {
		resByID[r.ID] = r
	}

	css := in.CSS
	if strings.TrimSpace(css) == "" {
		css = scene.CSS
	}
	effectiveCSS := css
	var rules []*Rule
	var layers []Layer

	base := ParseCSS(css, "sheet-seed", "")
	rules = append(rules, base.Rules...)
	layers = mergeLayers(layers, base.Layers)

	// Resource-bound component sheets participate only when their resource is loaded.
	for _, sheet := range scene.Sheets {
		if sheet.ResourceID == "" {
			continue
		}
		res, ok := resByID[sheet.ResourceID]
		if !ok || !res.Loaded {
			continue
		}
		parsed := ParseCSS(sheet.Source, sheet.ID, sheet.ResourceID)
		rules = append(rules, parsed.Rules...)
		layers = mergeLayers(layers, parsed.Layers)
		effectiveCSS += "\n\n/* === " + sheet.Label + "（资源已加载） === */\n" + sheet.Source
	}

	bg := in.Background
	if bg != nil {
		parsedBG := ParseCSS(bg.CSS, "background:"+bg.ID, "")
		rules = append(rules, parsedBG.Rules...)
		layers = mergeLayers(layers, parsedBG.Layers)
		effectiveCSS += "\n\n/* === 后台变化：" + bg.Label + " === */\n" + bg.CSS
	}
	parseMs := float64(phase().Microseconds()) / 1000

	idx := BuildIndex(scene.DOM)
	nodes := flattenNodes(scene.DOM)
	matchStart := time.Now()

	// Custom-property values are resolved per node with the same cascade ranking.
	rawCandidates := collectCandidates(rules, nodes, idx, resources)
	matchMs := float64(time.Since(matchStart).Microseconds()) / 1000

	cascadeStart := time.Now()
	byNodeProp := map[string][]*Candidate{}
	customByNode := map[string]map[string]string{}

	// Rank custom properties first so var() substitution can use them.
	customGroups := map[string][]*Candidate{}
	for _, c := range rawCandidates {
		if strings.HasPrefix(c.Property, "--") {
			key := c.NodeID + "|" + c.Property
			customGroups[key] = append(customGroups[key], c)
		}
	}
	for key, group := range customGroups {
		rankCandidates(group)
		nodeID, prop := splitKey(key)
		if customByNode[nodeID] == nil {
			customByNode[nodeID] = map[string]string{}
		}
		customByNode[nodeID][prop] = group[0].Value
	}
	// Fixpoint substitution for chained var() references.
	for nodeID, vars := range customByNode {
		for k, v := range vars {
			vars[k] = substituteVars(v, vars, nil)
		}
		_ = nodeID
	}

	for _, c := range rawCandidates {
		if strings.HasPrefix(c.Property, "--") {
			c.Value = c.RawValue
			continue
		}
		vars := customByNode[c.NodeID]
		c.Value = substituteVars(c.RawValue, vars, nil)
		refs := extractResourceRefs(c.Property, c.RawValue, resources)
		c.ResourceRefs = refs
		for _, ref := range refs {
			if r, ok := resByID[ref.ResourceID]; ok && !r.Loaded {
				c.Gated = true
				c.GatedBy = appendUnique(c.GatedBy, ref.ResourceID)
			}
		}
		key := c.NodeID + "|" + c.Property
		byNodeProp[key] = append(byNodeProp[key], c)
	}
	for _, group := range byNodeProp {
		rankCandidates(group)
		for i, c := range group {
			c.Winner = i == 0
		}
	}
	cascadeMs := float64(time.Since(cascadeStart).Microseconds()) / 1000

	// Visibility pass: hidden attribute, display:none winner, visibility:hidden.
	hidden := map[string]string{}
	for _, n := range nodes {
		reason := ""
		if _, ok := n.Attrs["hidden"]; ok {
			reason = "元素带有 hidden 属性"
		}
		if g := byNodeProp[n.ID+"|display"]; len(g) > 0 && normalizeValue(g[0].Value) == "none" {
			reason = "display 计算值为 none（" + g[0].RuleID + "）"
		}
		if g := byNodeProp[n.ID+"|visibility"]; len(g) > 0 && normalizeValue(g[0].Value) == "hidden" {
			if reason == "" {
				reason = "visibility 计算值为 hidden"
			}
		}
		if reason != "" {
			hidden[n.ID] = reason
		}
	}
	// Propagate display:none / hidden-attribute hiding to descendants.
	for _, n := range nodes {
		reason := hidden[n.ID]
		hardHidden := strings.Contains(reason, "hidden 属性") || strings.Contains(reason, "display 计算值为 none")
		if !hardHidden {
			continue
		}
		var walk func(p *Node)
		walk = func(p *Node) {
			for _, ch := range p.Children {
				if _, ok := hidden[ch.ID]; !ok {
					hidden[ch.ID] = "祖先元素已隐藏，子树不参与诊断"
				}
				walk(ch)
			}
		}
		walk(n)
	}

	inheritStart := time.Now()
	elements := buildElementReports(scene, nodes, idx, byNodeProp, hidden)
	inheritMs := float64(time.Since(inheritStart).Microseconds()) / 1000

	conflicts, suppressed, skipped := buildConflicts(scene, nodes, byNodeProp, hidden, resources, bg)
	conflictByKey := map[string]*Conflict{}
	for _, cf := range append(append([]*Conflict{}, conflicts...), suppressed...) {
		conflictByKey[cf.NodeID+"|"+cf.Property] = cf
	}
	for i := range elements {
		er := &elements[i]
		for j := range er.Properties {
			tr := &er.Properties[j]
			if cf, ok := conflictByKey[er.NodeID+"|"+tr.Property]; ok && !cf.Suppressed {
				tr.ConflictID = cf.ID
				er.ConflictIDs = append(er.ConflictIDs, cf.ID)
			}
		}
	}

	nodeViews := buildNodeViews(nodes, hidden)

	report := &Report{
		OK:         true,
		Sequence:   in.Sequence,
		CSSHash:    hashString(effectiveCSS + resourceStateKey(resources) + bgKey(bg)),
		Layers:     layers,
		Nodes:      nodeViews,
		Elements:   elements,
		Conflicts:  conflicts,
		Suppressed: suppressed,
		Skipped:    skipped,
		Resources:  resources,
		PreviewCSS: effectiveCSS,
		SelectedID: in.SelectedID,
		Measurement: StepTiming{
			ParseMs:   round2(parseMs),
			MatchMs:   round2(matchMs),
			CascadeMs: round2(cascadeMs),
			InheritMs: round2(inheritMs),
		},
	}
	report.Measurement.TotalMs = round2(float64(time.Since(t0).Microseconds()) / 1000)
	return report
}

func resourceStateKey(rs []Resource) string {
	var b strings.Builder
	for _, r := range rs {
		b.WriteString(r.ID)
		b.WriteByte('=')
		if r.Loaded {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
		b.WriteByte(';')
	}
	return b.String()
}

func bgKey(bg *BackgroundEvent) string {
	if bg == nil {
		return ""
	}
	return bg.ID + "|" + bg.CSS
}

func effectiveResources(scene *Scene, override map[string]bool) []Resource {
	out := make([]Resource, len(scene.Resources))
	copy(out, scene.Resources)
	for i := range out {
		if v, ok := override[out[i].ID]; ok {
			out[i].Loaded = v
		} else {
			out[i].Loaded = out[i].DefaultLoaded
		}
	}
	return out
}

func mergeLayers(dst []Layer, src []Layer) []Layer {
	seen := map[string]bool{}
	for _, l := range dst {
		seen[l.Name] = true
	}
	for _, l := range src {
		if !seen[l.Name] {
			dst = append(dst, l)
			seen[l.Name] = true
		}
	}
	sort.SliceStable(dst, func(i, j int) bool { return dst[i].Index < dst[j].Index })
	return dst
}

func flattenNodes(root *Node) []*Node {
	var out []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		out = append(out, n)
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}

func buildNodeViews(nodes []*Node, hidden map[string]string) []NodeView {
	views := make([]NodeView, 0, len(nodes))
	var depthOf func(id string) int
	depthOf = func(id string) int { return 0 }
	_ = depthOf
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		classes := strings.Fields(n.Attrs["class"])
		_, isHidden := hidden[n.ID]
		views = append(views, NodeView{
			ID: n.ID, Tag: strings.ToLower(n.Tag), Label: NodeLabel(n.ID),
			Depth: depth, ParentID: n.ParentID, Classes: classes,
			Hidden: isHidden, Text: n.Text,
		})
		for _, c := range n.Children {
			walk(c, depth+1)
		}
	}
	if len(nodes) > 0 {
		walk(nodes[0], 0)
	}
	return views
}

func collectCandidates(rules []*Rule, nodes []*Node, idx *DOMIndex, resources []Resource) []*Candidate {
	var out []*Candidate
	declSeq := 0
	for _, rule := range rules {
		if rule.AtRule != "" {
			continue
		}
		parsedSelectors := make([]*ComplexSelector, 0, len(rule.Selectors))
		for _, raw := range rule.Selectors {
			parsedSelectors = append(parsedSelectors, ParseSelector(raw))
		}
		for _, n := range nodes {
			for si, cs := range parsedSelectors {
				if cs.HasPseudoElement {
					continue
				}
				if !idx.Match(cs, n) {
					continue
				}
				matchedSelector := rule.Selectors[si]
				for _, decl := range rule.Decls {
					if strings.HasPrefix(decl.Property, "@") {
						continue
					}
					declSeq++
					c := &Candidate{
						Property:        decl.Property,
						NodeID:          n.ID,
						RuleID:          rule.ID,
						RuleLabel:       rule.Label,
						Selector:        matchedSelector,
						Layer:           rule.Layer,
						LayerIndex:      rule.LayerIndex,
						Specificity:     cs.Spec,
						SpecificityText: cs.Spec.String(),
						Value:           decl.Value,
						RawValue:        decl.RawValue,
						Important:       decl.Important,
						Origin:          "author",
						SourceOrder:     declSeq,
						SourceLine:      decl.Line,
						StylesheetID:    rule.StylesheetID,
					}
					refs := extractResourceRefs(decl.Property, decl.RawValue, resources)
					c.ResourceRefs = refs
					out = append(out, c)
				}
			}
		}
	}
	// Inline style attributes participate with inline specificity.
	inlineSeq := 1_000_000
	for _, n := range nodes {
		style := n.Attrs["style"]
		if strings.TrimSpace(style) == "" {
			continue
		}
		for _, decl := range parseDeclarations(style, 1) {
			inlineSeq++
			c := &Candidate{
				Property: decl.Property, NodeID: n.ID, RuleID: "inline-" + n.ID,
				RuleLabel: "元素 style 属性", Selector: `style=""`,
				LayerIndex: -1, Specificity: Specificity{1, 0, 0, 0}, SpecificityText: "inline",
				Value: decl.Value, RawValue: decl.RawValue, Important: decl.Important,
				Origin: "inline", SourceOrder: inlineSeq, SourceLine: 1, StylesheetID: "inline",
			}
			refs := extractResourceRefs(decl.Property, decl.RawValue, resources)
			c.ResourceRefs = refs
			out = append(out, c)
		}
	}
	return out
}

func rankCandidates(group []*Candidate) {
	sort.SliceStable(group, func(i, j int) bool {
		return compareRank(group[i], group[j]) > 0
	})
	for _, c := range group {
		c.RankKey = rankDimensions(c)
	}
}

func rankDimensions(c *Candidate) []int {
	layerPri := 100
	if !c.Important {
		if c.LayerIndex >= 0 {
			layerPri = 10 + c.LayerIndex
		}
	} else if c.LayerIndex >= 0 {
		layerPri = 100 - c.LayerIndex
	} else {
		layerPri = 0
	}
	imp := 0
	if c.Important {
		imp = 1
	}
	return []int{imp, layerPri, c.Specificity[0], c.Specificity[1], c.Specificity[2], c.Specificity[3], c.SourceOrder}
}

func compareRank(a, b *Candidate) int {
	da, db := rankDimensions(a), rankDimensions(b)
	for i := range da {
		if da[i] != db[i] {
			if da[i] > db[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

func splitKey(key string) (nodeID, prop string) {
	i := strings.Index(key, "|")
	return key[:i], key[i+1:]
}

func appendUnique(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func round2(f float64) float64 {
	return float64(int(f*100+0.5)) / 100
}
