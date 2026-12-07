package engine

import (
	"testing"

	"cfeditor/internal/model"
)

func findDiag(diags []model.Diagnostic, code string) *model.Diagnostic {
	for i := range diags {
		if diags[i].Code == code {
			return &diags[i]
		}
	}
	return nil
}

func TestUnreachableNode(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{
			{ID: "a"}, {ID: "b"}, {ID: "x"}, {ID: "y"},
		},
		Edges: []model.Edge{
			{ID: "e1", From: "a", To: "b", Kind: model.EdgeSequence},
			// Isolated component with a cycle: no entry node can reach it.
			{ID: "e2", From: "x", To: "y", Kind: model.EdgeSequence},
			{ID: "e3", From: "y", To: "x", Kind: model.EdgeSequence},
		},
	}
	diags := Validate(g)
	set := map[string]bool{}
	for _, d := range diags {
		if d.Code == "NODE_UNREACHABLE" {
			for _, id := range d.NodeIDs {
				set[id] = true
			}
		}
	}
	if !set["x"] || !set["y"] {
		t.Fatalf("isolated component nodes must be unreachable: %+v", diags)
	}
}

func TestMutexConflict(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		Edges: []model.Edge{
			{ID: "e1", From: "a", To: "b", Kind: model.EdgeSequence},
			{ID: "e2", From: "b", To: "c", Kind: model.EdgeSequence},
			{ID: "m1", From: "a", To: "c", Kind: model.EdgeMutex},
		},
	}
	diags := Validate(g)
	d := findDiag(diags, "MUTEX_CONFLICT")
	if d == nil {
		t.Fatalf("expected MUTEX_CONFLICT, got %+v", diags)
	}
	// Every finding must trace back to the original edge objects.
	for _, id := range d.EdgeIDs {
		if id == "" {
			t.Fatal("diagnostic carries an empty edge reference")
		}
	}
	if len(d.NodeIDs) != 2 || d.NodeIDs[0] != "a" || d.NodeIDs[1] != "c" {
		t.Fatalf("mutex diagnostic missing node refs: %+v", d)
	}
}

func TestMutexWithoutFlowPathIsClean(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{{ID: "a"}, {ID: "b"}},
		Edges: []model.Edge{
			{ID: "m1", From: "a", To: "b", Kind: model.EdgeMutex},
		},
	}
	if d := findDiag(Validate(g), "MUTEX_CONFLICT"); d != nil {
		t.Fatalf("unexpected mutex conflict: %+v", d)
	}
}

func TestFallbackCycle(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		Edges: []model.Edge{
			{ID: "e1", From: "a", To: "b", Kind: model.EdgeSequence},
			{ID: "e2", From: "b", To: "c", Kind: model.EdgeSequence},
			{ID: "e3", From: "c", To: "a", Kind: model.EdgeFallback},
		},
	}
	d := findDiag(Validate(g), "FALLBACK_CYCLE")
	if d == nil {
		t.Fatalf("expected FALLBACK_CYCLE, got %+v", Validate(g))
	}
	if len(d.Cycle) != 3 {
		t.Fatalf("expected 3 nodes in cycle, got %v", d.Cycle)
	}
}

func TestPureSequenceCycle(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{{ID: "a"}, {ID: "b"}},
		Edges: []model.Edge{
			{ID: "e1", From: "a", To: "b", Kind: model.EdgeSequence},
			{ID: "e2", From: "b", To: "a", Kind: model.EdgeSequence},
		},
	}
	if d := findDiag(Validate(g), "SEQUENCE_CYCLE"); d == nil {
		t.Fatalf("expected SEQUENCE_CYCLE, got %+v", Validate(g))
	}
	if d := findDiag(Validate(g), "FALLBACK_CYCLE"); d != nil {
		t.Fatalf("did not expect FALLBACK_CYCLE")
	}
}

func TestReachabilityStartsFromStartNodes(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{
			{ID: "s", Kind: "start"},
			{ID: "a", Kind: "task"},
			// Zero-indegree node that is NOT a start node: unreachable.
			{ID: "orphan", Kind: "task"},
		},
		Edges: []model.Edge{
			{ID: "e1", From: "s", To: "a", Kind: model.EdgeSequence},
		},
	}
	set := map[string]bool{}
	for _, d := range Validate(g) {
		if d.Code == "NODE_UNREACHABLE" {
			for _, id := range d.NodeIDs {
				set[id] = true
			}
		}
	}
	if !set["orphan"] {
		t.Fatalf("non-start zero-indegree node must be unreachable: %v", set)
	}
	if set["s"] || set["a"] {
		t.Fatalf("reachable nodes must not be flagged: %v", set)
	}
}

func TestCollapseDoesNotChangeSemantics(t *testing.T) {
	g := &model.Graph{
		Nodes: []model.Node{
			{ID: "a"}, {ID: "b"}, {ID: "b2", Collapsed: true},
		},
		Edges: []model.Edge{
			{ID: "e1", From: "a", To: "b", Kind: model.EdgeSequence},
		},
	}
	before := Validate(g)
	g.Nodes[0].Collapsed = true
	after := Validate(g)
	if len(before) != len(after) {
		t.Fatalf("collapse changed diagnostics: %v vs %v", before, after)
	}
}
