package engine

import (
	"sort"

	"cfeditor/internal/model"
)

// Edge decision labels returned by an example run.
const (
	DecisionTaken        = "taken"         // 进入当前执行路径
	DecisionNoRule       = "no_rule"       // 无规则绑定，直接通过
	DecisionStaleVersion = "stale_version" // 绑定的规则版本不是当前版本
	DecisionUnknownRule  = "unknown_rule"  // 规则不存在
)

// EdgeDecision explains why an outgoing edge was or was not taken.
type EdgeDecision struct {
	EdgeID         string `json:"edgeId"`
	From           string `json:"from"`
	To             string `json:"to"`
	Kind           string `json:"kind"`
	RuleID         string `json:"ruleId,omitempty"`
	BoundVersion   int    `json:"boundVersion,omitempty"`
	CurrentVersion int    `json:"currentVersion,omitempty"`
	Decision       string `json:"decision"`
}

// RunStep records one visited node and the evaluation of its outgoing edges.
type RunStep struct {
	NodeID   string         `json:"nodeId"`
	Outgoing []EdgeDecision `json:"outgoing"`
}

// RunResult is the trace of one example run. Only edges taken while
// matching the rule's *current* version belong to the highlighted path.
type RunResult struct {
	StartNode    string    `json:"startNode"`
	Steps        []RunStep `json:"steps"`
	VisitedNodes []string  `json:"visitedNodes"`
	TakenEdges   []string  `json:"takenEdges"`
	StaleEdges   []string  `json:"staleEdges"`
	Stopped      string    `json:"stoppedReason"`
}

// Run executes a deterministic example run over g. At each node the first
// passing flow edge (sequence before fallback, then edge ID order) is
// taken; mutex edges never carry flow.
func Run(g *model.Graph, startNode string) RunResult {
	current := map[string]int{}
	known := map[string]map[int]bool{}
	for _, r := range g.Rules {
		current[r.ID] = r.Current
		known[r.ID] = map[int]bool{}
		for _, rv := range r.Versions {
			known[r.ID][rv.Version] = true
		}
	}

	out := map[string][]model.Edge{}
	indeg := map[string]int{}
	nodeSet := map[string]bool{}
	for _, n := range g.Nodes {
		nodeSet[n.ID] = true
	}
	for _, e := range flowEdges(g) {
		if !nodeSet[e.From] || !nodeSet[e.To] {
			continue
		}
		out[e.From] = append(out[e.From], e)
		indeg[e.To]++
	}
	for from := range out {
		sort.Slice(out[from], func(i, j int) bool {
			if out[from][i].Kind != out[from][j].Kind {
				return out[from][i].Kind == model.EdgeSequence
			}
			return out[from][i].ID < out[from][j].ID
		})
	}

	start := startNode
	if start == "" || !nodeSet[start] {
		var entries []string
		for _, n := range g.Nodes {
			// Only explicit start nodes are entries; container groups
			// and orphan tasks never begin a run.
			if n.Kind == "start" {
				entries = append(entries, n.ID)
			}
		}
		if len(entries) == 0 {
			for _, n := range g.Nodes {
				if indeg[n.ID] == 0 && n.Kind != "group" {
					entries = append(entries, n.ID)
				}
			}
		}
		sort.Strings(entries)
		if len(entries) == 0 && len(g.Nodes) > 0 {
			start = g.Nodes[0].ID
		} else if len(entries) > 0 {
			start = entries[0]
		}
	}

	res := RunResult{StartNode: start}
	if start == "" {
		res.Stopped = "empty_graph"
		return res
	}

	visited := map[string]bool{}
	cur := start
	for {
		if visited[cur] {
			res.Stopped = "cycle_terminated"
			break
		}
		visited[cur] = true
		res.VisitedNodes = append(res.VisitedNodes, cur)
		step := RunStep{NodeID: cur}
		var taken *model.Edge
		for _, e := range out[cur] {
			d := EdgeDecision{
				EdgeID: e.ID, From: e.From, To: e.To, Kind: e.Kind,
				RuleID: e.RuleID, BoundVersion: e.RuleVersion,
			}
			if e.RuleID == "" {
				d.Decision = DecisionNoRule
			} else if vers, ok := known[e.RuleID]; !ok {
				d.Decision = DecisionUnknownRule
			} else {
				d.CurrentVersion = current[e.RuleID]
				if !vers[e.RuleVersion] {
					d.Decision = DecisionUnknownRule
				} else if e.RuleVersion != current[e.RuleID] {
					d.Decision = DecisionStaleVersion
					res.StaleEdges = append(res.StaleEdges, e.ID)
				} else {
					d.Decision = DecisionTaken
				}
			}
			step.Outgoing = append(step.Outgoing, d)
			if taken == nil && (d.Decision == DecisionTaken || d.Decision == DecisionNoRule) {
				edge := e
				taken = &edge
			}
		}
		res.Steps = append(res.Steps, step)
		if taken == nil {
			res.Stopped = "terminal_node"
			break
		}
		res.TakenEdges = append(res.TakenEdges, taken.ID)
		cur = taken.To
	}
	return res
}
