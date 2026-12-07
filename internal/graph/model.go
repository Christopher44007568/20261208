package graph

// Node 是图中的路线点。Closed 表示该点被关闭，Folded 仅为视图折叠，
// 不参与任何路径语义判断（折叠不改变图语义）。
type Node struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Closed bool    `json:"closed"`
	Folded bool    `json:"folded"`
	// Access 表示允许访问的角色，空表示无访问限制。
	Access []string `json:"access,omitempty"`
}

// Direction 为边的方向约束。
type Direction string

const (
	OneWay   Direction = "oneway"
	BiDirect Direction = "bidirect"
)

// Edge 是两个路线点之间的路段，携带方向、容量、时段、访问四类约束。
type Edge struct {
	ID        string    `json:"id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Direction Direction `json:"direction"`
	Weight    float64   `json:"weight"`
	// Capacity 为该路段当前剩余容量，0 表示满载不可通行。
	Capacity int `json:"capacity"`
	// WindowStart/WindowEnd 为可通行时段（分钟，0-1440）；
	// WindowStart == WindowEnd 表示全天开放。
	WindowStart int      `json:"windowStart"`
	WindowEnd   int      `json:"windowEnd"`
	Access      []string `json:"access,omitempty"`
}

// Graph 是带约束的有向图。
type Graph struct {
	Nodes map[string]*Node
	Edges map[string]*Edge
	// adj 按节点保存出边，双向边同时登记两个方向。
	adj map[string][]*Edge
}

// New 校验并构建图，登记双向边的两个方向。
func New(nodes []Node, edges []Edge) (*Graph, error) {
	g := &Graph{
		Nodes: map[string]*Node{},
		Edges: map[string]*Edge{},
		adj:   map[string][]*Edge{},
	}
	for i := range nodes {
		n := nodes[i]
		if _, dup := g.Nodes[n.ID]; dup {
			return nil, errf("duplicate node id: %s", n.ID)
		}
		g.Nodes[n.ID] = &n
	}
	for i := range edges {
		e := edges[i]
		if _, dup := g.Edges[e.ID]; dup {
			return nil, errf("duplicate edge id: %s", e.ID)
		}
		if g.Nodes[e.From] == nil || g.Nodes[e.To] == nil {
			return nil, errf("edge %s references unknown node", e.ID)
		}
		if e.Direction != OneWay && e.Direction != BiDirect {
			return nil, errf("edge %s has invalid direction", e.ID)
		}
		g.Edges[e.ID] = &e
		g.adj[e.From] = append(g.adj[e.From], &e)
		if e.Direction == BiDirect {
			g.adj[e.To] = append(g.adj[e.To], &e)
		}
	}
	return g, nil
}

// Out 返回节点的出边（含双向边登记的反向）。
func (g *Graph) Out(nodeID string) []*Edge {
	return g.adj[nodeID]
}

// EdgeHead 按通行方向取边的目标节点；反向通行双向边时同样成立。
func (g *Graph) EdgeHead(e *Edge, fromID string) (string, bool) {
	switch {
	case e.From == fromID:
		return e.To, true
	case e.Direction == BiDirect && e.To == fromID:
		return e.From, true
	default:
		return "", false
	}
}

// WindowOpen 判断给定出发时刻（分钟）是否落在开放时段内。
func (e *Edge) WindowOpen(minute int) bool {
	if e.WindowStart == e.WindowEnd {
		return true
	}
	if e.WindowStart < e.WindowEnd {
		return minute >= e.WindowStart && minute < e.WindowEnd
	}
	// 跨午夜时段，例如 22:00-06:00。
	return minute >= e.WindowStart || minute < e.WindowEnd
}

func (g *Graph) NodeIDs() []string {
	ids := make([]string, 0, len(g.Nodes))
	for id := range g.Nodes {
		ids = append(ids, id)
	}
	return ids
}
