package engine

import (
	"sort"

	"cfeditor/internal/model"
)

// Validate runs every constraint check against g and returns diagnostics.
// Collapsed state is intentionally ignored: folding never changes semantics.
func Validate(g *model.Graph) []model.Diagnostic {
	v := &validator{g: g}
	v.index()
	v.checkEndpoints()
	v.checkDuplicates()
	v.checkReachability()
	v.checkMutex()
	v.checkCycles()
	v.checkRuleBindings()
	sort.SliceStable(v.out, func(i, j int) bool {
		if v.out[i].Code != v.out[j].Code {
			return v.out[i].Code < v.out[j].Code
		}
		return v.out[i].Message < v.out[j].Message
	})
	return v.out
}

type validator struct {
	g     *model.Graph
	nodes map[string]*model.Node
	out   []model.Diagnostic
}

func (v *validator) index() {
	v.nodes = make(map[string]*model.Node, len(v.g.Nodes))
	for i := range v.g.Nodes {
		v.nodes[v.g.Nodes[i].ID] = &v.g.Nodes[i]
	}
}

func (v *validator) checkEndpoints() {
	for i := range v.g.Edges {
		e := &v.g.Edges[i]
		if _, ok := v.nodes[e.From]; !ok {
			v.out = append(v.out, model.Diagnostic{
				Code: "EDGE_ENDPOINT_MISSING", Severity: model.SeverityError,
				Message: "edge source node does not exist: " + e.From,
				EdgeIDs: []string{e.ID}, NodeIDs: []string{e.From},
			})
		}
		if _, ok := v.nodes[e.To]; !ok {
			v.out = append(v.out, model.Diagnostic{
				Code: "EDGE_ENDPOINT_MISSING", Severity: model.SeverityError,
				Message: "edge target node does not exist: " + e.To,
				EdgeIDs: []string{e.ID}, NodeIDs: []string{e.To},
			})
		}
		if e.From == e.To {
			v.out = append(v.out, model.Diagnostic{
				Code: "EDGE_SELF_LOOP", Severity: model.SeverityError,
				Message: "self-loop edge on node " + e.From,
				EdgeIDs: []string{e.ID}, NodeIDs: []string{e.From},
			})
		}
	}
}

func (v *validator) checkDuplicates() {
	seen := map[string]string{} // from|to|kind -> first edge id
	parallel := map[string][]string{}
	for i := range v.g.Edges {
		e := &v.g.Edges[i]
		key := e.From + "|" + e.To + "|" + e.Kind
		if first, ok := seen[key]; ok {
			v.out = append(v.out, model.Diagnostic{
				Code: "EDGE_DUPLICATE", Severity: model.SeverityError,
				Message: "duplicate " + e.Kind + " edge " + e.ID + " (same as " + first + ")",
				EdgeIDs: []string{first, e.ID}, NodeIDs: []string{e.From, e.To},
			})
		} else {
			seen[key] = e.ID
		}
		pkey := e.From + "|" + e.To
		parallel[pkey] = append(parallel[pkey], e.ID)
	}
	for _, ids := range parallel {
		kinds := map[string]bool{}
		for _, id := range ids {
			for i := range v.g.Edges {
				if v.g.Edges[i].ID == id {
					kinds[v.g.Edges[i].Kind] = true
				}
			}
		}
		if len(kinds) > 1 {
			sort.Strings(ids)
			v.out = append(v.out, model.Diagnostic{
				Code: "EDGE_KIND_CONFLICT", Severity: model.SeverityError,
				Message: "parallel edges with incompatible kinds between the same nodes",
				EdgeIDs: ids,
			})
		}
	}
}

// flowEdges returns sequence and fallback edges; mutex edges are not flow.
func flowEdges(g *model.Graph) []model.Edge {
	var out []model.Edge
	for _, e := range g.Edges {
		if e.Kind == model.EdgeSequence || e.Kind == model.EdgeFallback {
			out = append(out, e)
		}
	}
	return out
}

func (v *validator) checkReachability() {
	adj := map[string][]string{}
	for _, e := range flowEdges(v.g) {
		if _, ok := v.nodes[e.From]; !ok {
			continue
		}
		if _, ok := v.nodes[e.To]; !ok {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
	}
	visited := map[string]bool{}
	var queue []string
	for _, n := range v.g.Nodes {
		if n.Kind == "start" {
			queue = append(queue, n.ID)
		}
	}
	// Documents without an explicit start node keep the old convention:
	// every zero-indegree node acts as an entry.
	if len(queue) == 0 {
		indeg := map[string]int{}
		for _, next := range adj {
			for _, to := range next {
				indeg[to]++
			}
		}
		for _, n := range v.g.Nodes {
			if indeg[n.ID] == 0 {
				queue = append(queue, n.ID)
			}
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		for _, next := range adj[cur] {
			if !visited[next] {
				queue = append(queue, next)
			}
		}
	}
	var unreachable []string
	for _, n := range v.g.Nodes {
		if !visited[n.ID] {
			unreachable = append(unreachable, n.ID)
		}
	}
	sort.Strings(unreachable)
	for _, id := range unreachable {
		v.out = append(v.out, model.Diagnostic{
			Code: "NODE_UNREACHABLE", Severity: model.SeverityWarning,
			Message: "node is not reachable from any entry node: " + id,
			NodeIDs: []string{id},
		})
	}
}

func (v *validator) checkMutex() {
	flowAdj := map[string][]model.Edge{}
	for _, e := range flowEdges(v.g) {
		flowAdj[e.From] = append(flowAdj[e.From], e)
	}
	for i := range v.g.Edges {
		m := &v.g.Edges[i]
		if m.Kind != model.EdgeMutex {
			continue
		}
		pathAB := findPath(flowAdj, m.From, m.To)
		pathBA := findPath(flowAdj, m.To, m.From)
		if len(pathAB) > 0 || len(pathBA) > 0 {
			d := model.Diagnostic{
				Code: "MUTEX_CONFLICT", Severity: model.SeverityError,
				Message: "mutex edge " + m.ID + " conflicts with an existing flow path",
				EdgeIDs: []string{m.ID}, NodeIDs: []string{m.From, m.To},
			}
			d.EdgeIDs = append(d.EdgeIDs, pathAB...)
			d.EdgeIDs = append(d.EdgeIDs, pathBA...)
			v.out = append(v.out, d)
		}
	}
}

// findPath returns the edge IDs of any directed flow path from->to.
func findPath(adj map[string][]model.Edge, from, to string) []string {
	if from == to {
		return nil
	}
	prevEdge := map[string]string{}
	visited := map[string]bool{from: true}
	queue := []string{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range adj[cur] {
			if visited[e.To] {
				continue
			}
			visited[e.To] = true
			prevEdge[e.To] = e.ID
			if e.To == to {
				var path []string
				for node := to; node != from; node = edgeSource(adj, prevEdge[node]) {
					path = append([]string{prevEdge[node]}, path...)
				}
				return path
			}
			queue = append(queue, e.To)
		}
	}
	return nil
}

func edgeSource(adj map[string][]model.Edge, edgeID string) string {
	for from, edges := range adj {
		for _, e := range edges {
			if e.ID == edgeID {
				return from
			}
		}
	}
	return ""
}

func (v *validator) checkCycles() {
	adj := map[string][]model.Edge{}
	for _, e := range flowEdges(v.g) {
		if _, ok := v.nodes[e.From]; !ok || !nodeExists(v.g, e.To) {
			continue
		}
		adj[e.From] = append(adj[e.From], e)
	}
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var nodeStack []string
	var edgeStack []string
	seenCycle := map[string]bool{}
	var dfs func(string)
	dfs = func(cur string) {
		color[cur] = gray
		nodeStack = append(nodeStack, cur)
		for _, e := range adj[cur] {
			if color[e.To] == white {
				edgeStack = append(edgeStack, e.ID)
				dfs(e.To)
				edgeStack = edgeStack[:len(edgeStack)-1]
			} else if color[e.To] == gray {
				idx := indexOf(nodeStack, e.To)
				cycNodes := append([]string{}, nodeStack[idx:]...)
				cycEdges := append([]string{}, edgeStack[idx:]...)
				cycEdges = append(cycEdges, e.ID)
				key := cycleKey(cycNodes)
				if seenCycle[key] {
					continue
				}
				seenCycle[key] = true
				hasFallback := false
				for _, id := range cycEdges {
					if edgeKind(v.g, id) == model.EdgeFallback {
						hasFallback = true
					}
				}
				d := model.Diagnostic{
					Message: "directed cycle detected: " + joinIDs(cycNodes),
					NodeIDs: cycNodes, EdgeIDs: cycEdges, Cycle: cycNodes,
				}
				if hasFallback {
					d.Code = "FALLBACK_CYCLE"
					d.Severity = model.SeverityError
					d.Message = "fallback loop detected: " + joinIDs(cycNodes)
				} else {
					d.Code = "SEQUENCE_CYCLE"
					d.Severity = model.SeverityError
					d.Message = "sequence cycle detected: " + joinIDs(cycNodes)
				}
				v.out = append(v.out, d)
			}
		}
		nodeStack = nodeStack[:len(nodeStack)-1]
		color[cur] = black
	}
	for _, n := range v.g.Nodes {
		if color[n.ID] == white {
			dfs(n.ID)
		}
	}
}

func (v *validator) checkRuleBindings() {
	ruleVers := map[string]map[int]bool{}
	for _, r := range v.g.Rules {
		ruleVers[r.ID] = map[int]bool{}
		for _, rv := range r.Versions {
			ruleVers[r.ID][rv.Version] = true
		}
	}
	for i := range v.g.Edges {
		e := &v.g.Edges[i]
		if e.RuleID == "" {
			continue
		}
		vers, ok := ruleVers[e.RuleID]
		if !ok {
			v.out = append(v.out, model.Diagnostic{
				Code: "RULE_UNKNOWN", Severity: model.SeverityWarning,
				Message: "edge references unknown rule " + e.RuleID,
				EdgeIDs: []string{e.ID},
			})
			continue
		}
		if !vers[e.RuleVersion] {
			v.out = append(v.out, model.Diagnostic{
				Code: "RULE_VERSION_UNKNOWN", Severity: model.SeverityWarning,
				Message: "edge references missing version of rule " + e.RuleID,
				EdgeIDs: []string{e.ID},
			})
		}
	}
}

func nodeExists(g *model.Graph, id string) bool {
	for _, n := range g.Nodes {
		if n.ID == id {
			return true
		}
	}
	return false
}

func edgeKind(g *model.Graph, id string) string {
	for _, e := range g.Edges {
		if e.ID == id {
			return e.Kind
		}
	}
	return ""
}

func indexOf(s []string, v string) int {
	for i, item := range s {
		if item == v {
			return i
		}
	}
	return -1
}

// cycleKey canonicalizes a cycle node list by rotation so the same cycle
// discovered from different entry points is only reported once.
func cycleKey(nodes []string) string {
	minIdx := 0
	for i := 1; i < len(nodes); i++ {
		if nodes[i] < nodes[minIdx] {
			minIdx = i
		}
	}
	rotated := append(append([]string{}, nodes[minIdx:]...), nodes[:minIdx]...)
	key := joinIDs(rotated)
	rev := append(append([]string{}, rotated[0]), reverse(rotated[1:])...)
	revKey := joinIDs(rev)
	if revKey < key {
		return revKey
	}
	return key
}

func reverse(s []string) []string {
	out := make([]string, len(s))
	for i, v := range s {
		out[len(s)-1-i] = v
	}
	return out
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += " -> "
		}
		out += id
	}
	return out
}
