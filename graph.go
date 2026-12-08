package dqrulebench

import (
	"sort"
)

// Graph is the rule dependency graph. An edge rule -> dependency means the
// rule depends on the dependency (upstream rules evaluate first).
type Graph struct {
	rules map[string]Rule
	deps  map[string][]string // ruleID -> declared dependency IDs
}

// NewGraph builds a graph from the given rules. Unknown dependency IDs are
// retained as edges so callers can report them, but cycle/topo logic treats
// missing nodes as leaves.
func NewGraph(rules []Rule) *Graph {
	g := &Graph{rules: make(map[string]Rule, len(rules)), deps: make(map[string][]string)}
	for _, r := range rules {
		g.rules[r.ID] = r
		deps := append([]string(nil), r.DependsOn...)
		sort.Strings(deps)
		g.deps[r.ID] = deps
	}
	return g
}

// DetectCycle returns a cycle path that starts and ends with the repeated
// node, e.g. ["rc_a","rc_b","rc_a"], or nil when the graph is acyclic.
func (g *Graph) DetectCycle() []string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(g.rules))
	stack := make([]string, 0, len(g.rules))
	var cycle []string

	var visit func(id string) bool
	visit = func(id string) bool {
		color[id] = gray
		stack = append(stack, id)
		for _, dep := range g.deps[id] {
			if _, known := g.rules[dep]; !known {
				continue
			}
			switch color[dep] {
			case white:
				if visit(dep) {
					return true
				}
			case gray:
				// Back edge id -> dep; extract the cycle from dep's position.
				start := 0
				for i, n := range stack {
					if n == dep {
						start = i
						break
					}
				}
				cycle = append(append([]string(nil), stack[start:]...), dep)
				return true
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = black
		return false
	}

	ids := make([]string, 0, len(g.rules))
	for id := range g.rules {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if color[id] == white && visit(id) {
			return cycle
		}
	}
	return nil
}

// TopoOrder returns rule IDs with upstream dependencies first.
func (g *Graph) TopoOrder() ([]string, error) {
	if cycle := g.DetectCycle(); cycle != nil {
		return nil, &APIError{Code: CodeCycleBlocked, HTTP: 409,
			Message: "规则依赖存在环，演练已阻止",
			Details: map[string]any{"cycle": cycle}}
	}
	remaining := make(map[string]bool, len(g.rules))
	for id := range g.rules {
		remaining[id] = true
	}
	ordered := make([]string, 0, len(g.rules))
	for len(remaining) > 0 {
		progressed := false
		ids := make([]string, 0, len(remaining))
		for id := range remaining {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			ready := true
			for _, dep := range g.deps[id] {
				if _, ok := remaining[dep]; ok {
					ready = false
					break
				}
			}
			if ready {
				ordered = append(ordered, id)
				delete(remaining, id)
				progressed = true
				break
			}
		}
		if !progressed {
			return nil, newAPIError(CodeCycleBlocked, 409, "规则依赖图无法拓扑排序")
		}
	}
	return ordered, nil
}

// DownstreamClosure returns root plus every rule that transitively depends on
// root (directly or indirectly), ordered upstream-first where possible. The
// root is always the first element.
func (g *Graph) DownstreamClosure(root string) []string {
	// Reverse adjacency: dependency -> dependents.
	children := make(map[string][]string)
	for id, deps := range g.deps {
		for _, dep := range deps {
			children[dep] = append(children[dep], id)
		}
	}
	seen := map[string]bool{root: true}
	queue := []string{root}
	closure := make([]string, 0)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		closure = append(closure, cur)
		next := append([]string(nil), children[cur]...)
		sort.Strings(next)
		for _, child := range next {
			if !seen[child] {
				seen[child] = true
				queue = append(queue, child)
			}
		}
	}
	// Order the closure topologically (upstream first); root stays first by
	// construction because every other node is reached through it.
	if order, err := g.TopoOrder(); err == nil {
		rank := make(map[string]int, len(order))
		for i, id := range order {
			rank[id] = i
		}
		sort.SliceStable(closure, func(i, j int) bool { return rank[closure[i]] < rank[closure[j]] })
	}
	return closure
}

// ValidateCycle is a convenience used by the service before a rehearsal.
func ValidateCycle(rules []Rule) []string { return NewGraph(rules).DetectCycle() }

// DownstreamClosure is a package-level helper.
func DownstreamClosure(rules []Rule, root string) []string {
	return NewGraph(rules).DownstreamClosure(root)
}
