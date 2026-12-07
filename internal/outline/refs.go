package outline

// subtreeAnchorsLocked maps every node id in the subtree rooted at node to
// its current full anchor.
func (s *Store) subtreeAnchorsLocked(f *File, node *Node) map[string]string {
	out := map[string]string{}
	chain := s.ancestorSlugsLocked(f, node.ID)
	var walk func(n *Node, ancestors []string)
	walk = func(n *Node, ancestors []string) {
		out[n.ID] = Anchor(f.Name, ancestors)
		for _, c := range n.Children {
			walk(c, append(ancestors, c.Slug))
		}
	}
	walk(node, chain)
	return out
}

func (s *Store) ancestorSlugsLocked(f *File, id string) []string {
	var path []string
	var walk func(ns []*Node, trail []string) bool
	walk = func(ns []*Node, trail []string) bool {
		for _, n := range ns {
			t := append(append([]string{}, trail...), n.Slug)
			if n.ID == id {
				path = t
				return true
			}
			if walk(n.Children, t) {
				return true
			}
		}
		return false
	}
	walk(f.Root, nil)
	return path
}
