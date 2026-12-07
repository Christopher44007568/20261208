package engine

import (
	"testing"

	"cfeditor/internal/model"
)

func TestRunHighlightsOnlyCurrentRuleVersion(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{
			{ID: "a"}, {ID: "b"}, {ID: "c"},
		},
		Edges: []model.Edge{
			{ID: "e_v2", From: "a", To: "b", Kind: model.EdgeSequence, RuleID: "r1", RuleVersion: 2},
			{ID: "e_v1", From: "a", To: "c", Kind: model.EdgeSequence, RuleID: "r1", RuleVersion: 1},
		},
		Rules: []model.Rule{{
			ID: "r1", Current: 2,
			Versions: []model.RuleVersion{{Version: 1}, {Version: 2}},
		}},
	}
	res := Run(g, "a")
	if len(res.TakenEdges) != 1 || res.TakenEdges[0] != "e_v2" {
		t.Fatalf("current-version edge should be the only taken edge: %+v", res)
	}
	if len(res.StaleEdges) != 1 || res.StaleEdges[0] != "e_v1" {
		t.Fatalf("stale edge should be reported: %+v", res.StaleEdges)
	}
	if len(res.VisitedNodes) != 2 || res.VisitedNodes[1] != "b" {
		t.Fatalf("run should follow current version to node b: %+v", res.VisitedNodes)
	}
}

func TestRunNoRuleEdgesAlwaysFlow(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{{ID: "a"}, {ID: "b"}},
		Edges: []model.Edge{{ID: "e1", From: "a", To: "b", Kind: model.EdgeSequence}},
	}
	res := Run(g, "a")
	if res.Stopped != "terminal_node" || len(res.TakenEdges) != 1 {
		t.Fatalf("unexpected run result: %+v", res)
	}
}

func TestRunPrefersExplicitStartNode(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{
			{ID: "entry", Kind: "start"},
			{ID: "task", Kind: "task"},
			{ID: "box", Kind: "group"},
		},
		Edges: []model.Edge{
			{ID: "e1", From: "entry", To: "task", Kind: model.EdgeSequence},
		},
	}
	res := Run(g, "")
	if res.StartNode != "entry" {
		t.Fatalf("run must start at the start-kind node, got %q", res.StartNode)
	}
	if len(res.VisitedNodes) != 2 || res.VisitedNodes[0] != "entry" {
		t.Fatalf("unexpected visited nodes: %+v", res.VisitedNodes)
	}
}

func TestRunTerminatesOnFallbackLoop(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{{ID: "a"}, {ID: "b"}},
		Edges: []model.Edge{
			{ID: "e1", From: "a", To: "b", Kind: model.EdgeSequence},
			{ID: "e2", From: "b", To: "a", Kind: model.EdgeFallback},
		},
	}
	res := Run(g, "a")
	if res.Stopped != "cycle_terminated" {
		t.Fatalf("expected cycle termination, got %q", res.Stopped)
	}
}
