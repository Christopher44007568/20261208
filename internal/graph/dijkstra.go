package graph

import "math"

// dijkstra 在约束过滤后的图上求 origin 到 destination 的最短路径。
// removedEdges/removedNodes 仅用于 Yen 算法临时屏蔽，不修改图本身。
// 返回路径上的节点序列与边序列；不可达时返回 nil。
func (g *Graph) dijkstra(origin, destination string, req FilterRequest,
	removedEdges map[string]bool, removedNodes map[string]bool,
	rejects *[]Reject) ([]string, []string) {

	if origin == destination {
		return []string{origin}, nil
	}
	dist := map[string]float64{origin: 0}
	prevNode := map[string]string{}
	prevEdge := map[string]string{}
	visited := map[string]bool{}

	for {
		cur := pickNearest(dist, visited)
		if cur == "" {
			return nil, nil
		}
		if cur == destination {
			return rebuildPath(origin, destination, prevNode, prevEdge)
		}
		visited[cur] = true

		for _, e := range g.Out(cur) {
			if removedEdges[e.ID] {
				continue
			}
			head, rj := g.Check(e, cur, req)
			if rj != nil {
				appendReject(rejects, *rj)
				continue
			}
			if removedNodes[head] || visited[head] {
				continue
			}
			nd := dist[cur] + e.Weight
			if old, ok := dist[head]; !ok || nd < old {
				dist[head] = nd
				prevNode[head] = cur
				prevEdge[head] = e.ID
			}
		}
	}
}

func pickNearest(dist map[string]float64, visited map[string]bool) string {
	best := ""
	bestD := math.Inf(1)
	for id, d := range dist {
		if !visited[id] && d < bestD {
			best, bestD = id, d
		}
	}
	return best
}

func rebuildPath(origin, destination string, prevNode, prevEdge map[string]string,
) ([]string, []string) {
	nodes := []string{destination}
	var edges []string
	for cur := destination; cur != origin; cur = prevNode[cur] {
		parent, ok := prevNode[cur]
		if !ok {
			return nil, nil
		}
		edges = append(edges, prevEdge[cur])
		nodes = append(nodes, parent)
	}
	reverse(nodes)
	reverse(edges)
	return nodes, edges
}

func reverse[T any](s []T) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

// appendReject 按 边+原因+方向 去重收集诊断记录。
func appendReject(rejects *[]Reject, r Reject) {
	for _, existing := range *rejects {
		if existing.EdgeID == r.EdgeID && existing.Reason == r.Reason &&
			existing.FromID == r.FromID {
			return
		}
	}
	*rejects = append(*rejects, r)
}
