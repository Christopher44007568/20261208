package store

import "cfeditor/internal/model"

// SeedGraph builds the demo document. It intentionally contains each
// constraint scenario so the diagnostics panel is meaningful on first load.
func SeedGraph() *model.Graph {
	return &model.Graph{
		Nodes: []model.Node{
			{ID: "n_start", Name: "Start", Kind: "start", X: 40, Y: 220, Width: 110, Height: 56},
			{ID: "n_review", Name: "Review", Kind: "task", X: 210, Y: 220, Width: 120, Height: 64},
			{ID: "n_approve", Name: "Approve", Kind: "task", X: 390, Y: 120, Width: 120, Height: 64},
			{ID: "n_reject", Name: "Reject", Kind: "task", X: 390, Y: 320, Width: 120, Height: 64},
			{ID: "n_group", Name: "Settlement Group", Kind: "group", X: 580, Y: 80, Width: 220, Height: 320, Collapsed: false},
			{ID: "n_pay", Name: "Pay", Kind: "task", X: 610, Y: 140, Width: 150, Height: 60, ParentID: "n_group"},
			{ID: "n_archive", Name: "Archive", Kind: "task", X: 610, Y: 280, Width: 150, Height: 60, ParentID: "n_group"},
			{ID: "n_end", Name: "End", Kind: "end", X: 860, Y: 220, Width: 100, Height: 56},
			// Orphan: no flow edge reaches it.
			{ID: "n_orphan", Name: "Orphan Task", Kind: "task", X: 210, Y: 460, Width: 130, Height: 60},
		},
		Edges: []model.Edge{
			{ID: "e1", From: "n_start", To: "n_review", Kind: model.EdgeSequence},
			{
				ID: "e2", From: "n_review", To: "n_approve", Kind: model.EdgeSequence,
				RuleID: "r_premium", RuleVersion: 2, Label: "premium v2",
			},
			{
				ID: "e3", From: "n_review", To: "n_reject", Kind: model.EdgeSequence,
				RuleID: "r_premium", RuleVersion: 1, Label: "premium v1 (stale)",
			},
			// Fallback: rejected work goes back to review, forming a fallback loop.
			{ID: "e4", From: "n_reject", To: "n_review", Kind: model.EdgeFallback, Label: "rework"},
			{ID: "e5", From: "n_approve", To: "n_pay", Kind: model.EdgeSequence},
			{ID: "e6", From: "n_pay", To: "n_archive", Kind: model.EdgeSequence},
			{ID: "e7", From: "n_archive", To: "n_end", Kind: model.EdgeSequence},
			// Mutex between approve/reject, conflicting with the fallback path.
			{ID: "e8", From: "n_approve", To: "n_reject", Kind: model.EdgeMutex, Label: "mutually exclusive"},
		},
		Rules: []model.Rule{
			{
				ID: "r_premium", Name: "Premium Routing", Current: 2,
				Versions: []model.RuleVersion{
					{Version: 1, When: "order.total < 1000", Note: "legacy threshold"},
					{Version: 2, When: "order.total >= 1000 OR customer.vip", Note: "current rule"},
				},
			},
		},
	}
}
