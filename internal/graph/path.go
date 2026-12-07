package graph

import "strings"

// Path 是一条候选路线，节点与边序列等长关系为 len(Edges)+1 == len(Nodes)。
type Path struct {
	Nodes  []string `json:"nodes"`
	Edges  []string `json:"edges"`
	Weight float64  `json:"weight"`
}

// SearchRequest 描述一次路线搜索的完整约束上下文。
type SearchRequest struct {
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
	K           int    `json:"k"`
	FilterRequest
}

// SearchResponse 返回候选路线（按权重升序）与过滤诊断。
type SearchResponse struct {
	Candidates []Path   `json:"candidates"`
	Rejects    []Reject `json:"rejects"`
	// Blocked 表示起终点本身不可用，搜索无法进行。
	Blocked *Reject `json:"blocked,omitempty"`
}

func nodeKey(nodes []string) string { return strings.Join(nodes, ">") }

func (g *Graph) pathWeight(edgeIDs []string) float64 {
	var total float64
	for _, id := range edgeIDs {
		total += g.Edges[id].Weight
	}
	return total
}

func (g *Graph) buildPath(nodes, edges []string) Path {
	return Path{Nodes: append([]string(nil), nodes...),
		Edges: append([]string(edges), nil...), Weight: g.pathWeight(edges)}
}
