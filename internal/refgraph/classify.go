package refgraph

import "fmt"

// Classify enriches raw references with status, cycle/dangling flags,
// Chinese reasons and denormalized endpoint names. It is pure: the input
// slices are not mutated and a fresh slice is returned.
func Classify(nodes []Node, refs []Reference) []Reference {
	byBiz := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		byBiz[n.BizNo] = n
	}

	cyclic := cyclicEdgeKeys(nodes, refs)

	out := make([]Reference, len(refs))
	for i, r := range refs {
		c := r
		c.Status = StatusValid
		c.Cycle = false
		c.Dangling = false
		c.Reason = ""

		if src, ok := byBiz[r.SourceBizNo]; ok {
			c.SourceName = src.Name
			c.SourceKind = src.Kind
		}
		if tgt, ok := byBiz[r.TargetBizNo]; ok {
			c.TargetName = tgt.Name
			c.TargetKind = tgt.Kind
		}

		target, targetOK := byBiz[r.TargetBizNo]
		if !targetOK {
			c.Status = StatusDangling
			c.Dangling = true
			c.TargetName = ""
			c.TargetKind = ""
			c.Reason = fmt.Sprintf(
				"目标业务编号 %q 在章节/术语/附件数据中匹配不到，已标记为悬空引用并隔离",
				r.TargetBizNo)
			out[i] = c
			continue
		}

		if cyclic[edgeKey(r.SourceBizNo, r.TargetBizNo, r.ID)] {
			c.Status = StatusCircular
			c.Cycle = true
			c.Reason = fmt.Sprintf(
				"引用 %s → %s 位于循环引用链中，重命名时跳过文本改写并单独标记隔离",
				r.SourceBizNo, r.TargetBizNo)
			_ = target
		}
		out[i] = c
	}
	return out
}

// BuildHealth aggregates counts and the isolated reference lists.
func BuildHealth(refs []Reference) Health {
	h := Health{CircularRefs: []Reference{}, DanglingRefs: []Reference{}}
	for _, r := range refs {
		switch r.Status {
		case StatusValid:
			h.ValidCount++
		case StatusCircular:
			h.CircularCount++
			h.CircularRefs = append(h.CircularRefs, r)
		case StatusDangling:
			h.DanglingCount++
			h.DanglingRefs = append(h.DanglingRefs, r)
		}
	}
	return h
}

func edgeKey(source, target, id string) string {
	return id + "|" + source + "->" + target
}

// cyclicEdgeKeys returns the keys of edges that lie on a directed cycle. An
// edge is cyclic when both endpoints belong to the same strongly connected
// component with more than one vertex, or when it is a self-reference.
func cyclicEdgeKeys(nodes []Node, refs []Reference) map[string]bool {
	known := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		known[n.BizNo] = true
	}

	adj := make(map[string][]string)
	for _, r := range refs {
		if known[r.SourceBizNo] && known[r.TargetBizNo] {
			adj[r.SourceBizNo] = append(adj[r.SourceBizNo], r.TargetBizNo)
		}
	}

	// Tarjan SCC.
	index := 0
	indices := make(map[string]int)
	low := make(map[string]int)
	onStack := make(map[string]bool)
	stack := []string{}
	comps := []map[string]int{} // component -> vertex -> 1
	compOf := make(map[string]int)

	var strongConnect func(v string)
	strongConnect = func(v string) {
		indices[v] = index
		low[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true

		for _, w := range adj[v] {
			if _, seen := indices[w]; !seen {
				strongConnect(w)
				if low[w] < low[v] {
					low[v] = low[w]
				}
			} else if onStack[w] {
				if indices[w] < low[v] {
					low[v] = indices[w]
				}
			}
		}

		if low[v] == indices[v] {
			compID := len(comps)
			members := map[string]int{}
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				members[w] = 1
				compOf[w] = compID
				if w == v {
					break
				}
			}
			comps = append(comps, members)
		}
	}

	for _, n := range nodes {
		if _, seen := indices[n.BizNo]; !seen {
			strongConnect(n.BizNo)
		}
	}

	cyclic := map[string]bool{}
	for _, r := range refs {
		if !known[r.SourceBizNo] || !known[r.TargetBizNo] {
			continue
		}
		sameComp := compOf[r.SourceBizNo] == compOf[r.TargetBizNo]
		selfLoop := r.SourceBizNo == r.TargetBizNo
		if sameComp && (len(comps[compOf[r.SourceBizNo]]) > 1 || selfLoop) {
			cyclic[edgeKey(r.SourceBizNo, r.TargetBizNo, r.ID)] = true
		}
	}
	return cyclic
}

// FindNode returns the node with the given business number.
func FindNode(nodes []Node, bizNo string) (Node, bool) {
	for _, n := range nodes {
		if n.BizNo == bizNo {
			return n, true
		}
	}
	return Node{}, false
}
