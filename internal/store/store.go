package store

import (
	"encoding/json"
	"fmt"
	"sync"

	"cfeditor/internal/engine"
	"cfeditor/internal/model"
)

const maxUndo = 50

type snapshot struct {
	UndoID string
	TxID   string
	Reason string
	Graph  *model.Graph
}

// Store is the in-memory application state, safe for concurrent use.
type Store struct {
	mu        sync.Mutex
	graph     *model.Graph
	undo      []snapshot
	txCounter int
}

// New seeds the store with the demo graph.
func New() *Store {
	return &Store{graph: SeedGraph()}
}

func cloneGraph(g *model.Graph) *model.Graph {
	data, err := json.Marshal(g)
	if err != nil {
		panic(err)
	}
	var copy_ model.Graph
	if err := json.Unmarshal(data, &copy_); err != nil {
		panic(err)
	}
	return &copy_
}

// Graph returns a deep copy so callers can never mutate state directly.
func (s *Store) Graph() *model.Graph {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneGraph(s.graph)
}

// CanUndo reports whether an undo snapshot exists.
func (s *Store) CanUndo() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.undo) > 0
}

func diffOf(objectType, action, id string, before, after interface{}) model.Diff {
	d := model.Diff{ObjectType: objectType, ObjectID: id, Action: action}
	if before != nil {
		d.Before = before
	}
	if after != nil {
		d.After = after
	}
	return d
}

// Apply runs req as a single transaction: every op applies to a private
// copy, so any structural failure rolls the whole batch back. Diffs are
// returned for both committed and failed attempts and always reference
// the original object ids.
func (s *Store) Apply(req model.TxRequest) model.TxResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.txCounter++
	txID := fmt.Sprintf("tx-%04d", s.txCounter)
	resp := model.TxResponse{TxID: txID}

	working := cloneGraph(s.graph)
	diffs, err := applyOps(working, req.Ops)
	resp.Diffs = diffs
	if err != nil {
		resp.Committed = false
		resp.Error = err.Error()
		resp.Diagnostics = engine.Validate(working)
		return resp
	}

	diags := engine.Validate(working)
	resp.Diagnostics = diags

	snap := snapshot{TxID: txID, Reason: req.Reason, Graph: cloneGraph(s.graph)}
	s.graph = working
	s.undo = append(s.undo, snap)
	if len(s.undo) > maxUndo {
		s.undo = s.undo[len(s.undo)-maxUndo:]
	}
	snap.UndoID = fmt.Sprintf("undo-%04d", len(s.undo))

	resp.Committed = true
	resp.UndoID = snap.UndoID
	resp.Graph = cloneGraph(s.graph)
	return resp
}

// Undo pops the latest snapshot, restoring both connections and layout.
func (s *Store) Undo() (*model.Graph, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.undo) == 0 {
		return nil, "", fmt.Errorf("nothing to undo")
	}
	snap := s.undo[len(s.undo)-1]
	s.undo = s.undo[:len(s.undo)-1]
	s.graph = cloneGraph(snap.Graph)
	return cloneGraph(s.graph), snap.TxID, nil
}

func applyOps(g *model.Graph, ops []model.Op) ([]model.Diff, error) {
	var diffs []model.Diff
	for idx, op := range ops {
		switch op.Type {
		case model.OpAddNode:
			if op.Node == nil {
				return diffs, fmt.Errorf("op %d: add_node requires node", idx)
			}
			if findNode(g, op.Node.ID) != nil {
				return diffs, fmt.Errorf("op %d: node id already exists: %s", idx, op.Node.ID)
			}
			g.Nodes = append(g.Nodes, *clonePtr(op.Node))
			diffs = append(diffs, diffOf("node", "add", op.Node.ID, nil, *op.Node))
		case model.OpUpdateNode:
			if op.Node == nil {
				return diffs, fmt.Errorf("op %d: update_node requires node", idx)
			}
			existing := findNode(g, op.Node.ID)
			if existing == nil {
				return diffs, fmt.Errorf("op %d: node not found: %s", idx, op.Node.ID)
			}
			before := *existing
			*existing = *clonePtr(op.Node)
			diffs = append(diffs, diffOf("node", "update", op.Node.ID, before, *existing))
		case model.OpRemoveNode:
			if op.Node == nil {
				return diffs, fmt.Errorf("op %d: remove_node requires node", idx)
			}
			existing := findNode(g, op.Node.ID)
			if existing == nil {
				return diffs, fmt.Errorf("op %d: node not found: %s", idx, op.Node.ID)
			}
			before := *existing
			g.Nodes = removeNode(g.Nodes, op.Node.ID)
			diffs = append(diffs, diffOf("node", "remove", op.Node.ID, before, nil))
			kept := g.Edges[:0]
			for _, e := range g.Edges {
				if e.From == op.Node.ID || e.To == op.Node.ID {
					diffs = append(diffs, diffOf("edge", "remove", e.ID, e, nil))
					continue
				}
				kept = append(kept, e)
			}
			g.Edges = kept
		case model.OpAddEdge:
			if op.Edge == nil {
				return diffs, fmt.Errorf("op %d: add_edge requires edge", idx)
			}
			if findEdge(g, op.Edge.ID) != nil {
				return diffs, fmt.Errorf("op %d: edge id already exists: %s", idx, op.Edge.ID)
			}
			if findNode(g, op.Edge.From) == nil || findNode(g, op.Edge.To) == nil {
				return diffs, fmt.Errorf("op %d: edge endpoints must exist", idx)
			}
			g.Edges = append(g.Edges, *cloneEdge(op.Edge))
			diffs = append(diffs, diffOf("edge", "add", op.Edge.ID, nil, *op.Edge))
		case model.OpRemoveEdge:
			if op.Edge == nil {
				return diffs, fmt.Errorf("op %d: remove_edge requires edge", idx)
			}
			existing := findEdge(g, op.Edge.ID)
			if existing == nil {
				return diffs, fmt.Errorf("op %d: edge not found: %s", idx, op.Edge.ID)
			}
			before := *existing
			g.Edges = removeEdge(g.Edges, op.Edge.ID)
			diffs = append(diffs, diffOf("edge", "remove", op.Edge.ID, before, nil))
		case model.OpSetRule:
			rule := findRule(g, op.RuleID)
			if rule == nil {
				return diffs, fmt.Errorf("op %d: rule not found: %s", idx, op.RuleID)
			}
			before := *rule
			found := false
			for _, rv := range rule.Versions {
				if rv.Version == op.Value {
					found = true
				}
			}
			if !found {
				return diffs, fmt.Errorf("op %d: rule %s has no version %d", idx, op.RuleID, op.Value)
			}
			rule.Current = op.Value
			diffs = append(diffs, diffOf("rule", "update", op.RuleID, before, *rule))
		default:
			return diffs, fmt.Errorf("op %d: unknown op type %q", idx, op.Type)
		}
	}
	return diffs, nil
}

func clonePtr(n *model.Node) *model.Node {
	data, _ := json.Marshal(n)
	var out model.Node
	_ = json.Unmarshal(data, &out)
	return &out
}

func cloneEdge(e *model.Edge) *model.Edge {
	data, _ := json.Marshal(e)
	var out model.Edge
	_ = json.Unmarshal(data, &out)
	return &out
}

func findNode(g *model.Graph, id string) *model.Node {
	for i := range g.Nodes {
		if g.Nodes[i].ID == id {
			return &g.Nodes[i]
		}
	}
	return nil
}

func findEdge(g *model.Graph, id string) *model.Edge {
	for i := range g.Edges {
		if g.Edges[i].ID == id {
			return &g.Edges[i]
		}
	}
	return nil
}

func findRule(g *model.Graph, id string) *model.Rule {
	for i := range g.Rules {
		if g.Rules[i].ID == id {
			return &g.Rules[i]
		}
	}
	return nil
}

func removeNode(nodes []model.Node, id string) []model.Node {
	out := nodes[:0]
	for _, n := range nodes {
		if n.ID != id {
			out = append(out, n)
		}
	}
	return out
}

func removeEdge(edges []model.Edge, id string) []model.Edge {
	out := edges[:0]
	for _, e := range edges {
		if e.ID != id {
			out = append(out, e)
		}
	}
	return out
}
