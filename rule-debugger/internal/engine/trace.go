package engine

import (
	"fmt"

	"ruledebugger/internal/expr"
)

// Step is one node evaluation record used for node-by-node highlighting.
type Step struct {
	Index       int    `json:"index"`
	NodeID      string `json:"nodeId"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Condition   string `json:"condition,omitempty"`
	Matched     *bool  `json:"matched,omitempty"`
	ResultValue string `json:"resultValue,omitempty"`
	Note        string `json:"note,omitempty"`
}

// Trace is the full, deterministic evaluation path for one variable set.
type Trace struct {
	GraphID      string   `json:"graphId"`
	GraphVersion int      `json:"graphVersion"`
	Steps        []Step   `json:"steps"`
	HitNodeIDs   []string `json:"hitNodeIds"`
	TakenEdges   []Edge   `json:"takenEdges"`
	ResultNodeID string   `json:"resultNodeId"`
	ResultLabel  string   `json:"resultLabel"`
	ResultValue  string   `json:"resultValue"`
	Error        string   `json:"error,omitempty"`
}

// Evaluate walks the graph and records every visited node. The graph and
// the input variables are never modified; variables are copied on entry.
func Evaluate(g *Graph, rawVars map[string]any) (*Trace, error) {
	if err := g.Compile(); err != nil {
		return nil, err
	}
	vars, err := ConvertVars(rawVars)
	if err != nil {
		return nil, err
	}

	trace := &Trace{
		GraphID:      g.ID,
		GraphVersion: g.Version,
		Steps:        []Step{},
		HitNodeIDs:   []string{},
		TakenEdges:   []Edge{},
	}

	start := g.StartNode()
	visited := map[string]bool{}
	current := start.ID

	for {
		if visited[current] {
			return nil, fmt.Errorf("规则图存在环路，节点 %s 被重复访问", current)
		}
		visited[current] = true

		node, ok := g.Node(current)
		if !ok {
			return nil, fmt.Errorf("节点不存在: %s", current)
		}
		step := Step{
			Index:  len(trace.Steps),
			NodeID: node.ID,
			Kind:   node.Kind,
			Label:  node.Label,
		}

		switch node.Kind {
		case KindStart:
			step.Note = "调试开始"
			trace.record(step)

		case KindCondition:
			matched, err := evaluateCondition(node, vars)
			if err != nil {
				return nil, fmt.Errorf("节点 %s 条件求值失败: %w", node.ID, err)
			}
			step.Condition = node.Condition
			step.Matched = &matched
			if matched {
				step.Note = "条件命中，走 true 分支"
			} else {
				step.Note = "条件未命中，走 false 分支"
			}
			trace.record(step)

			next, err := pickEdge(g, node.ID, matched)
			if err != nil {
				return nil, err
			}
			trace.TakenEdges = append(trace.TakenEdges, next)
			current = next.To
			continue

		case KindResult:
			val, err := evaluateResult(node, vars)
			if err != nil {
				return nil, fmt.Errorf("节点 %s 结果求值失败: %w", node.ID, err)
			}
			step.ResultValue = val
			step.Note = "到达最终结果"
			trace.record(step)
			trace.ResultNodeID = node.ID
			trace.ResultLabel = node.Label
			trace.ResultValue = val
			return trace, nil

		default:
			return nil, fmt.Errorf("节点 %s 的类型 %q 不支持", node.ID, node.Kind)
		}

		next, err := pickSingleEdge(g, current)
		if err != nil {
			return nil, err
		}
		trace.TakenEdges = append(trace.TakenEdges, next)
		current = next.To
	}
}

func (t *Trace) record(step Step) {
	t.Steps = append(t.Steps, step)
	t.HitNodeIDs = append(t.HitNodeIDs, step.NodeID)
}

func evaluateCondition(node *Node, vars map[string]expr.Value) (bool, error) {
	v, err := expr.EvaluateString(node.Condition, vars)
	if err != nil {
		return false, err
	}
	return v.BoolVal()
}

func evaluateResult(node *Node, vars map[string]expr.Value) (string, error) {
	if node.ResultValue == "" {
		return node.Label, nil
	}
	v, err := expr.EvaluateString(node.ResultValue, vars)
	if err != nil {
		return "", err
	}
	return v.Display(), nil
}

func pickEdge(g *Graph, from string, matched bool) (Edge, error) {
	want := "false"
	if matched {
		want = "true"
	}
	for _, e := range g.Outgoing(from) {
		if e.Take == want {
			return e, nil
		}
	}
	return Edge{}, fmt.Errorf("条件节点 %s 缺少 %s 分支", from, want)
}

func pickSingleEdge(g *Graph, from string) (Edge, error) {
	edges := g.Outgoing(from)
	if len(edges) != 1 {
		return Edge{}, fmt.Errorf("节点 %s 应恰好有一条出边，实际为 %d 条", from, len(edges))
	}
	return edges[0], nil
}
