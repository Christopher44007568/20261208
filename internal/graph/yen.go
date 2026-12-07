package graph

import "sort"

// Search 在当前图状态上执行 Yen K 最短无环路径搜索，
// 所有候选路线共享同一对起终点，便于用户横向比较。
func (g *Graph) Search(req SearchRequest) SearchResponse {
	k := req.K
	if k <= 0 {
		k = 3
	}
	if g.Nodes[req.Origin] == nil || g.Nodes[req.Destination] == nil {
		return SearchResponse{Blocked: &Reject{Reason: "input",
			Detail: "origin or destination does not exist"}}
	}
	if rj := g.OriginClosed(req.Origin); rj != nil {
		return SearchResponse{Blocked: rj}
	}

	var rejects []Reject
	firstNodes, firstEdges := g.dijkstra(req.Origin, req.Destination,
		req.FilterRequest, nil, nil, &rejects)
	if firstNodes == nil {
		return SearchResponse{Rejects: rejects}
	}

	confirmed := []Path{g.buildPath(firstNodes, firstEdges)}
	candidates := map[string]Path{}

	for len(confirmed) < k {
		base := confirmed[len(confirmed)-1]
		for i := 0; i < len(base.Nodes)-1; i++ {
			spurNode := base.Nodes[i]
			rootNodes := append([]string(nil), base.Nodes[:i+1]...)

			removedEdges := map[string]bool{}
			for _, p := range confirmed {
				if len(p.Nodes) > i && equalPrefix(p.Nodes[:i+1], rootNodes) {
					removedEdges[p.Edges[i]] = true
				}
			}
			removedNodes := map[string]bool{}
			for _, id := range rootNodes[:len(rootNodes)-1] {
				removedNodes[id] = true
			}

			spurNodes, spurEdges := g.dijkstra(spurNode, req.Destination,
				req.FilterRequest, removedEdges, removedNodes, &rejects)
			if spurNodes == nil {
				continue
			}
			totalNodes := append(append([]string(nil), rootNodes...), spurNodes[1:]...)
			totalEdges := append(append([]string(nil), base.Edges[:i]...), spurEdges...)
			key := nodeKey(totalNodes)
			if _, exists := candidates[key]; !exists {
				candidates[key] = g.buildPath(totalNodes, totalEdges)
			}
		}

		if len(candidates) == 0 {
			break
		}
		next := pickCheapest(candidates)
		confirmed = append(confirmed, next)
		delete(candidates, nodeKey(next.Nodes))
	}

	sort.SliceStable(confirmed, func(i, j int) bool {
		return confirmed[i].Weight < confirmed[j].Weight
	})
	return SearchResponse{Candidates: confirmed, Rejects: rejects}
}

func equalPrefix(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func pickCheapest(pool map[string]Path) Path {
	var best Path
	bestWeight := 0.0
	first := true
	for _, p := range pool {
		if first || p.Weight < bestWeight {
			best, bestWeight, first = p, p.Weight, false
		}
	}
	return best
}
