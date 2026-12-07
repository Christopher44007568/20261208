package table

// childrenMap builds parent -> ordered child IDs from the live record set.
func childrenMap(recs map[string]*Record) map[string][]*Record {
	out := map[string][]*Record{}
	for _, r := range recs {
		out[r.ParentID] = append(out[r.ParentID], r)
	}
	for pid := range out {
		sortRecords(out[pid])
	}
	return out
}

func sortRecords(rs []*Record) {
	for i := 1; i < len(rs); i++ {
		for j := i; j > 0 && rs[j-1].ChildOrder > rs[j].ChildOrder; j-- {
			rs[j-1], rs[j] = rs[j], rs[j-1]
		}
	}
}

// isDescendant reports whether candidate is node itself or a strict descendant.
func isDescendant(recs map[string]*Record, node, candidate string) bool {
	cur := candidate
	for cur != "" {
		if cur == node {
			return true
		}
		r, ok := recs[cur]
		if !ok {
			return false
		}
		cur = r.ParentID
	}
	return false
}

// descendantSet returns the node plus every descendant ID.
func descendantSet(recs map[string]*Record, node string) map[string]bool {
	set := map[string]bool{node: true}
	kids := childrenMap(recs)
	var stack []string
	for _, r := range kids[node] {
		stack = append(stack, r.ID)
	}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if set[id] {
			continue
		}
		set[id] = true
		stack = append(stack, kidIDs(kids[id])...)
	}
	return set
}

func kidIDs(rs []*Record) []string {
	ids := make([]string, len(rs))
	for i, r := range rs {
		ids[i] = r.ID
	}
	return ids
}

// depth returns 0 for roots.
func depth(recs map[string]*Record, id string) int {
	d := 0
	cur := id
	for {
		r, ok := recs[cur]
		if !ok || r.ParentID == "" {
			return d
		}
		d++
		cur = r.ParentID
	}
}

// ancestors returns the IDs from the record's parent up to the root.
func ancestors(recs map[string]*Record, id string) []string {
	var out []string
	cur := recs[id].ParentID
	for cur != "" {
		out = append(out, cur)
		r, ok := recs[cur]
		if !ok {
			break
		}
		cur = r.ParentID
	}
	return out
}
