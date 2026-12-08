package a11y

import (
	"fmt"
	"sort"
	"strings"
)

type flatNode struct {
	node       *Node
	parent     *flatNode
	path       string
	parentPath string
	depth      int
	order      int
	children   []*flatNode
}

type nodeMatch struct {
	before    *flatNode
	after     *flatNode
	alignment string
	ambiguous bool
}

type diffEngine struct {
	before    []*flatNode
	after     []*flatNode
	matches   []*nodeMatch
	matchedB  map[*flatNode]*nodeMatch
	matchedA  map[*flatNode]*nodeMatch
	nextOrder int
}

func flattenTree(root *Node) []*flatNode {
	out := make([]*flatNode, 0)
	var walk func(n *Node, parent *flatNode, depth int) *flatNode
	walk = func(n *Node, parent *flatNode, depth int) *flatNode {
		if n == nil {
			return nil
		}
		segment := n.Name
		if segment == "" {
			segment = n.Role
		}
		path := segment
		parentPath := ""
		if parent != nil {
			path = parent.path + "  ›  " + segment
			parentPath = parent.path
		}
		flat := &flatNode{
			node:       n,
			parent:     parent,
			path:       path,
			parentPath: parentPath,
			depth:      depth,
			order:      len(out),
		}
		out = append(out, flat)
		for _, child := range n.Children {
			flat.children = append(flat.children, walk(child, flat, depth+1))
		}
		return flat
	}
	walk(root, nil, 0)
	return out
}

func newEngine(before, after *Node) *diffEngine {
	return &diffEngine{
		before:   flattenTree(before),
		after:    flattenTree(after),
		matchedB: map[*flatNode]*nodeMatch{},
		matchedA: map[*flatNode]*nodeMatch{},
	}
}

func (e *diffEngine) pair(b, a *flatNode, alignment string, ambiguous bool) *nodeMatch {
	if b == nil || a == nil || e.matchedB[b] != nil || e.matchedA[a] != nil {
		return nil
	}
	m := &nodeMatch{before: b, after: a, alignment: alignment, ambiguous: ambiguous}
	e.matches = append(e.matches, m)
	e.matchedB[b] = m
	e.matchedA[a] = m
	return m
}

func groupBy(nodes []*flatNode, key func(*flatNode) string) map[string][]*flatNode {
	out := map[string][]*flatNode{}
	for _, n := range nodes {
		out[key(n)] = append(out[key(n)], n)
	}
	return out
}

func exactKey(n *flatNode) string {
	return n.node.Role + "\x00" + n.node.Name
}

func (e *diffEngine) exactChildren(parent *nodeMatch) {
	if parent == nil {
		return
	}
	beforeGroups := groupBy(parent.before.children, exactKey)
	afterGroups := groupBy(parent.after.children, exactKey)
	keys := make([]string, 0, len(beforeGroups))
	for key := range beforeGroups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		bs := beforeGroups[key]
		as := afterGroups[key]
		limit := len(bs)
		if len(as) < limit {
			limit = len(as)
		}
		for i := 0; i < limit; i++ {
			m := e.pair(bs[i], as[i], "角色 + 名称 + 父级", len(bs) > 1 && len(as) > 1)
			e.exactChildren(m)
		}
	}
}

func (e *diffEngine) unmatchedBefore() []*flatNode {
	out := make([]*flatNode, 0)
	for _, n := range e.before {
		if e.matchedB[n] == nil {
			out = append(out, n)
		}
	}
	return out
}

func (e *diffEngine) unmatchedAfter() []*flatNode {
	out := make([]*flatNode, 0)
	for _, n := range e.after {
		if e.matchedA[n] == nil {
			out = append(out, n)
		}
	}
	return out
}

func (e *diffEngine) matchUniqueGlobal(before, after []*flatNode) []*nodeMatch {
	bg := groupBy(before, exactKey)
	ag := groupBy(after, exactKey)
	keys := make([]string, 0, len(bg))
	for key := range bg {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	created := make([]*nodeMatch, 0)
	for _, key := range keys {
		bs, as := bg[key], ag[key]
		if len(bs) != 1 || len(as) != 1 {
			continue
		}
		if bs[0].parent == nil && as[0].parent == nil {
			continue
		}
		m := e.pair(bs[0], as[0], "角色 + 名称（跨父级迁移）", false)
		if m != nil {
			created = append(created, m)
			e.exactChildren(m)
		}
	}
	return created
}

func (e *diffEngine) matchByDOMID() {
	before := e.unmatchedBefore()
	after := e.unmatchedAfter()
	bg := groupBy(before, func(n *flatNode) string { return n.node.DOMID })
	ag := groupBy(after, func(n *flatNode) string { return n.node.DOMID })
	for domID, bs := range bg {
		if domID == "" || len(bs) != 1 {
			continue
		}
		as := ag[domID]
		if len(as) != 1 {
			continue
		}
		m := e.pair(bs[0], as[0], "服务端 DOM 锚点 + 父级", false)
		if m != nil {
			e.exactChildren(m)
		}
	}
}

func nameAffinity(a, b string) float64 {
	if a == b {
		return 1
	}
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 || len(rb) == 0 {
		return 0
	}
	common := 0
	seen := map[rune]bool{}
	for _, r := range ra {
		seen[r] = true
	}
	for _, r := range rb {
		if seen[r] {
			common++
		}
	}
	score := float64(common) / float64(len(ra)+len(rb)-common)
	if strings.Contains(a, b) || strings.Contains(b, a) {
		score += 0.35
	}
	if score > 1 {
		return 1
	}
	return score
}

func (e *diffEngine) matchLocalFallback() {
	for _, pair := range e.matches {
		if pair.before == nil || pair.after == nil {
			continue
		}
		bs, as := e.leftoverChildren(pair)
		if len(bs) == 0 || len(as) == 0 {
			continue
		}

		// A role-only change keeps an accessible name and is unambiguous.
		bNames := groupBy(bs, func(n *flatNode) string { return n.node.Name })
		aNames := groupBy(as, func(n *flatNode) string { return n.node.Name })
		for name, bList := range bNames {
			if name == "" || len(bList) != 1 {
				continue
			}
			if aList := aNames[name]; len(aList) == 1 {
				m := e.pair(bList[0], aList[0], "名称 + 父级（角色变化）", false)
				if m != nil {
					e.exactChildren(m)
				}
			}
		}

		bs, as = e.leftoverChildren(pair)
		bRoles := groupBy(bs, func(n *flatNode) string { return n.node.Role })
		aRoles := groupBy(as, func(n *flatNode) string { return n.node.Role })
		for role, bList := range bRoles {
			if len(bList) != 1 {
				continue
			}
			aList := aRoles[role]
			if len(aList) != 1 {
				continue
			}
			if nameAffinity(bList[0].node.Name, aList[0].node.Name) < 0.2 {
				continue
			}
			m := e.pair(bList[0], aList[0], "角色 + 父级 + 名称相似度", false)
			if m != nil {
				e.exactChildren(m)
			}
		}
	}
}

func (e *diffEngine) leftoverChildren(parent *nodeMatch) ([]*flatNode, []*flatNode) {
	bs, as := make([]*flatNode, 0), make([]*flatNode, 0)
	for _, child := range parent.before.children {
		if e.matchedB[child] == nil {
			bs = append(bs, child)
		}
	}
	for _, child := range parent.after.children {
		if e.matchedA[child] == nil {
			as = append(as, child)
		}
	}
	return bs, as
}

func calcDiff(before, after *Node) ([]Diff, Summary) {
	e := newEngine(before, after)
	if before == nil || after == nil {
		return nil, Summary{}
	}
	root := e.pair(e.before[0], e.after[0], "根节点 · 角色 + 名称", false)
	e.exactChildren(root)
	e.matchUniqueGlobal(e.unmatchedBefore(), e.unmatchedAfter())
	e.matchByDOMID()
	e.matchLocalFallback()
	e.matchUniqueGlobal(e.unmatchedBefore(), e.unmatchedAfter())
	e.matchLocalFallback()

	diffs := e.buildDiffs()
	summary := e.summarize(diffs)
	return diffs, summary
}

func (e *diffEngine) summarize(diffs []Diff) Summary {
	s := Summary{
		Total:       len(diffs),
		Matched:     len(e.matches),
		BeforeNodes: len(e.before),
		AfterNodes:  len(e.after),
	}
	for _, d := range diffs {
		if d.Kind == "added" {
			s.Added++
		}
		if d.Kind == "removed" {
			s.Removed++
		}
		for _, f := range d.Fields {
			switch f.Field {
			case "role":
				s.Role++
			case "name":
				s.Name++
			case "states":
				s.State++
			case "parent":
				s.Parent++
			}
		}
		if d.Conflict {
			s.Conflict++
		}
	}
	return s
}

func diffNode(n *flatNode) *DiffNode {
	if n == nil {
		return nil
	}
	parentID, parentPath := "", ""
	if n.parent != nil {
		parentID = n.parent.node.ID
		parentPath = n.parent.path
	}
	return &DiffNode{
		ID:          n.node.ID,
		Role:        n.node.Role,
		Name:        n.node.Name,
		States:      append([]string{}, n.node.States...),
		Path:        n.path,
		ParentID:    parentID,
		ParentPath:  parentPath,
		DOMID:       n.node.DOMID,
		DOMPath:     n.node.DOMPath,
		DOMSelector: n.node.DOMSelector,
	}
}

func stateString(states []string) string {
	if len(states) == 0 {
		return "无"
	}
	return strings.Join(states, ", ")
}

func subtreeIDs(n *flatNode) []string {
	if n == nil {
		return []string{}
	}
	out := []string{n.node.ID}
	for _, child := range n.children {
		out = append(out, subtreeIDs(child)...)
	}
	return out
}

func stableDiffID(b, a *flatNode) string {
	if b != nil && a != nil {
		return fmt.Sprintf("d-%s-%s", b.node.ID, a.node.ID)
	}
	if b != nil {
		return "removed-" + b.node.ID
	}
	return "added-" + a.node.ID
}
