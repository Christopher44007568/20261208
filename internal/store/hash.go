package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"routeconstraint/internal/graph"
)

// graphHashLocked 对影响路径语义的状态求指纹：
// 节点关闭状态、边容量/时段/访问/方向。折叠状态刻意排除，
// 使“折叠不改变图语义”可通过哈希一致性直接验证。
func (s *Store) graphHashLocked() string {
	var b strings.Builder
	nodeIDs := make([]string, 0, len(s.g.Nodes))
	for id := range s.g.Nodes {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)
	for _, id := range nodeIDs {
		n := s.g.Nodes[id]
		fmt.Fprintf(&b, "n:%s closed=%v access=%s;", id, n.Closed, strings.Join(n.Access, ","))
	}
	for _, e := range sortedEdges(s.g) {
		fmt.Fprintf(&b, "e:%s %s->%s %s w=%v cap=%d win=%d-%d acc=%s;",
			e.ID, e.From, e.To, e.Direction, e.Weight, e.Capacity,
			e.WindowStart, e.WindowEnd, strings.Join(e.Access, ","))
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:16])
}

// GraphHash 是 graphHashLocked 的加锁导出版本。
func (s *Store) GraphHash() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.graphHashLocked()
}

func sortedEdges(g *graph.Graph) []*graph.Edge {
	edges := make([]*graph.Edge, 0, len(g.Edges))
	for _, e := range g.Edges {
		edges = append(edges, e)
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].ID < edges[j].ID })
	return edges
}
