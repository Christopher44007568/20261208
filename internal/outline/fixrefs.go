package outline

import "strings"

// fixRefsLocked rewrites only links whose targets point at the moved
// subtree. Links inside collapsed chapters are recomputed too and flagged.
func (s *Store) fixRefsLocked(oldAnchors, newAnchors map[string]string, collapsed map[string]bool) []LinkChange {
	remap := map[string]string{}
	for id, oldA := range oldAnchors {
		if newA, ok := newAnchors[id]; ok && newA != oldA {
			remap[oldA] = newA
		}
	}
	var affected []LinkChange
	for _, f := range s.files {
		var walk func(ns []*Node)
		walk = func(ns []*Node) {
			for _, n := range ns {
				for _, l := range n.Links {
					if newT, ok := remap[l.Target]; ok {
						oldT := l.Target
						affected = append(affected, LinkChange{
							LinkID:      l.ID,
							FileID:      f.ID,
							FileName:    f.Name,
							NodeID:      n.ID,
							NodeTitle:   n.Title,
							Text:        l.Text,
							OldTarget:   oldT,
							NewTarget:   newT,
							InCollapsed: collapsed[n.ID],
						})
						l.Target = newT
						n.Body = strings.ReplaceAll(n.Body, "]("+oldT+")", "]("+newT+")")
					}
				}
				walk(n.Children)
			}
		}
		walk(f.Root)
	}
	return affected
}

// reindexLocked refreshes derived data: link resolution (TargetID) and
// anchor validity across all files.
func (s *Store) reindexLocked() {
	anchors := map[string]string{}
	for _, f := range s.files {
		var walk func(ns []*Node, trail []string)
		walk = func(ns []*Node, trail []string) {
			for _, n := range ns {
				t := append(append([]string{}, trail...), n.Slug)
				anchors[Anchor(f.Name, t)] = n.ID
				walk(n.Children, t)
			}
		}
		walk(f.Root, nil)
	}
	for _, f := range s.files {
		var walk func(ns []*Node)
		walk = func(ns []*Node) {
			for _, n := range ns {
				for _, l := range n.Links {
					l.TargetID = anchors[l.Target]
				}
				walk(n.Children)
			}
		}
		walk(f.Root)
	}
}

func cloneFiles(files []*File) []*File {
	out := make([]*File, len(files))
	for i, f := range files {
		out[i] = &File{ID: f.ID, Name: f.Name, Root: cloneNodes(f.Root)}
	}
	return out
}

func cloneNodes(ns []*Node) []*Node {
	out := make([]*Node, len(ns))
	for i, n := range ns {
		c := *n
		links := make([]*Link, len(n.Links))
		for j, l := range n.Links {
			lc := *l
			links[j] = &lc
		}
		c.Links = links
		c.Children = cloneNodes(n.Children)
		out[i] = &c
	}
	return out
}
