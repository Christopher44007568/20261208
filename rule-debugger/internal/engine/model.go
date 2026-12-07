package engine

import "fmt"

const (
	KindStart     = "start"
	KindCondition = "condition"
	KindResult    = "result"
)

// Graph is an immutable rule graph served by the debug stub.
type Graph struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     int            `json:"version"`
	Description string         `json:"description"`
	Nodes       []Node         `json:"nodes"`
	Edges       []Edge         `json:"edges"`
	Vars        map[string]any `json:"vars"`

	nodeByID map[string]*Node
	children map[string][]Edge
}

// Node is a single rule-graph node.
type Node struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Condition   string `json:"condition,omitempty"`
	ResultValue string `json:"resultValue,omitempty"`
	Description string `json:"description,omitempty"`
}

// Edge connects two nodes. For condition nodes, Take is "true" or "false".
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Take string `json:"take,omitempty"`
}

// Compile validates the graph and builds lookup indexes without mutating
// the original node/edge slices.
func (g *Graph) Compile() error {
	g.nodeByID = make(map[string]*Node, len(g.Nodes))
	g.children = make(map[string][]Edge, len(g.Nodes))
	var starts int
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if _, dup := g.nodeByID[n.ID]; dup {
			return fmt.Errorf("节点 ID 重复: %s", n.ID)
		}
		g.nodeByID[n.ID] = n
		if n.Kind == KindStart {
			starts++
		}
	}
	if starts != 1 {
		return fmt.Errorf("规则图必须恰好包含一个 start 节点，当前为 %d 个", starts)
	}
	for _, e := range g.Edges {
		if _, ok := g.nodeByID[e.From]; !ok {
			return fmt.Errorf("边的起点不存在: %s", e.From)
		}
		if _, ok := g.nodeByID[e.To]; !ok {
			return fmt.Errorf("边的终点不存在: %s", e.To)
		}
		g.children[e.From] = append(g.children[e.From], e)
	}
	return nil
}

func (g *Graph) Node(id string) (*Node, bool) {
	n, ok := g.nodeByID[id]
	return n, ok
}

func (g *Graph) Outgoing(id string) []Edge {
	return g.children[id]
}

func (g *Graph) StartNode() *Node {
	for i := range g.Nodes {
		if g.Nodes[i].Kind == KindStart {
			return &g.Nodes[i]
		}
	}
	return nil
}
