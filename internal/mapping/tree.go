package mapping

import "fmt"

// Leaves returns all leaf nodes in display order, each paired with its group
// path. Field identity is the stable node ID and never depends on position.
func Leaves(nodes []HeaderNode) []HeaderNode {
	var out []HeaderNode
	var walk func(ns []HeaderNode, path string)
	walk = func(ns []HeaderNode, path string) {
		for _, n := range ns {
			cur := path
			if cur != "" {
				cur += " / "
			}
			cur += n.Label
			if n.IsLeaf() {
				leaf := n
				leaf.Leaf.Path = cur
				out = append(out, leaf)
				continue
			}
			walk(n.Children, cur)
		}
	}
	walk(nodes, "")
	return out
}

// FindLeaf locates a leaf by its stable identity.
func FindLeaf(nodes []HeaderNode, leafID string) (HeaderNode, bool) {
	for _, leaf := range Leaves(nodes) {
		if leaf.ID == leafID {
			return leaf, true
		}
	}
	return HeaderNode{}, false
}

// CloneTree deep-copies a header tree so snapshots never alias live state.
func CloneTree(nodes []HeaderNode) []HeaderNode {
	out := make([]HeaderNode, len(nodes))
	for i, n := range nodes {
		out[i] = n
		if n.Children != nil {
			out[i].Children = CloneTree(n.Children)
		}
		if n.Leaf != nil {
			leaf := *n.Leaf
			out[i].Leaf = &leaf
		}
	}
	return out
}

// CloneBindings returns a value copy of a binding slice.
func CloneBindings(bs []Binding) []Binding {
	out := make([]Binding, len(bs))
	copy(out, bs)
	return out
}

// ReorderLeaves reorders the groups/leaves of the tree so that leaf nodes
// appear in the order given by orderedLeafIDs. Existing tree structure is
// preserved; only child ordering inside groups is touched. Bindings are keyed
// by identity and are intentionally left untouched.
func ReorderLeaves(tree []HeaderNode, orderedLeafIDs []string) ([]HeaderNode, error) {
	have := map[string]bool{}
	for _, leaf := range Leaves(tree) {
		have[leaf.ID] = true
	}
	if len(orderedLeafIDs) != len(have) {
		return nil, fmt.Errorf("reorder expects %d leaf ids, got %d", len(have), len(orderedLeafIDs))
	}
	pos := make(map[string]int, len(orderedLeafIDs))
	for i, id := range orderedLeafIDs {
		if !have[id] {
			return nil, fmt.Errorf("unknown leaf id %q in reorder request", id)
		}
		pos[id] = i
	}
	return reorderRec(CloneTree(tree), pos), nil
}

func reorderRec(nodes []HeaderNode, pos map[string]int) []HeaderNode {
	for i := range nodes {
		if len(nodes[i].Children) > 0 {
			nodes[i].Children = reorderRec(nodes[i].Children, pos)
		}
	}
	// Only reorder a level when it directly contains leaves; mixed levels are
	// left alone to keep group structure intact.
	if len(nodes) > 0 && nodes[0].IsLeaf() {
		indexed := append([]HeaderNode(nil), nodes...)
		sortLeaves(indexed, pos)
		return indexed
	}
	if len(nodes) > 1 {
		// Dragging a header group: order sub-groups by the earliest display
		// position of any leaf they contain. Structure itself never changes.
		indexed := append([]HeaderNode(nil), nodes...)
		for i := 1; i < len(indexed); i++ {
			for j := i; j > 0 && groupPos(indexed[j], pos) < groupPos(indexed[j-1], pos); j-- {
				indexed[j], indexed[j-1] = indexed[j-1], indexed[j]
			}
		}
		return indexed
	}
	return nodes
}

// groupPos returns the smallest leaf position reachable from a group node.
func groupPos(n HeaderNode, pos map[string]int) int {
	min := int(^uint(0) >> 1) // max int
	var walk func(HeaderNode)
	walk = func(node HeaderNode) {
		if node.IsLeaf() {
			if p, ok := pos[node.ID]; ok && p < min {
				min = p
			}
			return
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(n)
	return min
}

func sortLeaves(nodes []HeaderNode, pos map[string]int) {
	for i := 1; i < len(nodes); i++ {
		for j := i; j > 0 && pos[nodes[j].ID] < pos[nodes[j-1].ID]; j-- {
			nodes[j], nodes[j-1] = nodes[j-1], nodes[j]
		}
	}
}
