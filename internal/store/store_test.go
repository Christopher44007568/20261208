package store

import (
	"testing"

	"cfeditor/internal/model"
)

func TestBatchTransactionCommitsAndUndoes(t *testing.T) {
	s := New()
	before := s.Graph()
	nodeCount := len(before.Nodes)

	resp := s.Apply(model.TxRequest{
		Reason: "batch add",
		Ops: []model.Op{
			{Type: model.OpAddNode, Node: &model.Node{ID: "n_x", Name: "X", X: 10, Y: 20, Width: 50, Height: 50}},
			{Type: model.OpAddNode, Node: &model.Node{ID: "n_y", Name: "Y", X: 30, Y: 40, Width: 50, Height: 50}},
			{Type: model.OpAddEdge, Edge: &model.Edge{ID: "e_xy", From: "n_x", To: "n_y", Kind: model.EdgeSequence}},
		},
	})
	if !resp.Committed {
		t.Fatalf("transaction should commit: %s", resp.Error)
	}
	if len(s.Graph().Nodes) != nodeCount+2 {
		t.Fatal("batch nodes were not added")
	}
	if len(resp.Diffs) != 3 {
		t.Fatalf("expected 3 traceable diffs, got %d", len(resp.Diffs))
	}

	g, txID, err := s.Undo()
	if err != nil {
		t.Fatal(err)
	}
	if txID != resp.TxID {
		t.Fatalf("undo should reference original tx %s, got %s", resp.TxID, txID)
	}
	if len(g.Nodes) != nodeCount {
		t.Fatal("undo did not restore node set")
	}
}

func TestFailedTransactionRollsBackEverything(t *testing.T) {
	s := New()
	before := s.Graph()

	resp := s.Apply(model.TxRequest{
		Ops: []model.Op{
			{Type: model.OpAddNode, Node: &model.Node{ID: "n_tmp", Name: "Tmp", Width: 10, Height: 10}},
			// Structural failure: endpoints do not exist.
			{Type: model.OpAddEdge, Edge: &model.Edge{ID: "e_bad", From: "n_tmp", To: "n_missing", Kind: model.EdgeSequence}},
		},
	})
	if resp.Committed {
		t.Fatal("transaction must not commit")
	}
	after := s.Graph()
	if len(after.Nodes) != len(before.Nodes) {
		t.Fatal("failed transaction must leave the graph untouched")
	}
	// Diffs still trace back to the original object ids for review.
	if len(resp.Diffs) == 0 || resp.Diffs[0].ObjectID != "n_tmp" {
		t.Fatalf("failed attempt should still return traceable diffs: %+v", resp.Diffs)
	}
	if s.CanUndo() {
		t.Fatal("failed transaction must not create an undo snapshot")
	}
}

func TestUndoRestoresLayoutAndCollapse(t *testing.T) {
	s := New()
	resp := s.Apply(model.TxRequest{
		Ops: []model.Op{
			{
				Type: model.OpUpdateNode,
				Node: &model.Node{
					ID: "n_start", Name: "Start", Kind: "start",
					X: 300, Y: 300, Width: 110, Height: 56, Collapsed: true,
				},
			},
		},
	})
	if !resp.Committed {
		t.Fatal(resp.Error)
	}
	g, _, err := s.Undo()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range g.Nodes {
		if n.ID == "n_start" {
			if n.X != 40 || n.Y != 220 || n.Collapsed {
				t.Fatalf("undo must restore layout and collapse state, got %+v", n)
			}
			return
		}
	}
	t.Fatal("n_start disappeared after undo")
}

func TestRemoveNodeCascadesEdgesWithDiffs(t *testing.T) {
	s := New()
	resp := s.Apply(model.TxRequest{
		Ops: []model.Op{{Type: model.OpRemoveNode, Node: &model.Node{ID: "n_reject"}}},
	})
	if !resp.Committed {
		t.Fatal(resp.Error)
	}
	var edgeDiffs int
	for _, d := range resp.Diffs {
		if d.ObjectType == "edge" && d.Action == "remove" {
			edgeDiffs++
		}
	}
	// e3 review->reject, e4 reject->review, e8 approve->reject
	if edgeDiffs != 3 {
		t.Fatalf("expected 3 cascaded edge removals, got %d", edgeDiffs)
	}
}
