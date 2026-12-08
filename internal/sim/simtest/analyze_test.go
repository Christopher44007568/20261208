package simtest

import (
	"testing"

	"fpdebug/internal/analyzer"
	"fpdebug/internal/model"
	"fpdebug/internal/sim"
)

func scenarioResponse(t *testing.T, reqID string) model.AnalyzeResponse {
	t.Helper()
	for i, scenario := range sim.Scenarios() {
		if scenario.ReqID != reqID {
			continue
		}
		req := sim.BuildRequest(i, scenario)
		return analyzer.Analyze(req)
	}
	t.Fatalf("scenario %s not found", reqID)
	return model.AnalyzeResponse{}
}

func findNode(t *testing.T, resp model.AnalyzeResponse, id string) model.NodeResult {
	t.Helper()
	for _, node := range resp.Nodes {
		if node.NodeID == id {
			return node
		}
	}
	t.Fatalf("node %s missing", id)
	return model.NodeResult{}
}

func TestHiddenTargetHasConcreteReasonAndAlternative(t *testing.T) {
	resp := scenarioResponse(t, "sim-baseline")
	node := findNode(t, resp, "adv-tags")
	if node.Reachable {
		t.Fatal("adv-tags should be blocked")
	}
	if len(node.Blockers) == 0 || node.Blockers[0].Code != model.ReasonHiddenAttr {
		t.Fatalf("want hidden-attr blocker, got %+v", node.Blockers)
	}
	if len(node.Alternatives) == 0 {
		t.Fatal("expected alternative entry for hidden control")
	}
	if node.Alternatives[0].TargetID != "btn-advanced-toggle" {
		t.Fatalf("want advanced toggle alternative, got %+v", node.Alternatives[0])
	}
}

func TestOverlayTrapBoundary(t *testing.T) {
	resp := scenarioResponse(t, "sim-modal-open")
	if !resp.Overlay.Active || resp.Overlay.OverlayID != "overlay-new" {
		t.Fatalf("overlay not active: %+v", resp.Overlay)
	}
	outside := findNode(t, resp, "row-view-1")
	if outside.Reachable {
		t.Fatal("outside control must be blocked by the trap")
	}
	if outside.Blockers[0].Code != model.ReasonOverlayTrap {
		t.Fatalf("want overlay-trap, got %+v", outside.Blockers)
	}
	inside := findNode(t, resp, "dlg-confirm")
	if !inside.Reachable || inside.Scope != "overlay" {
		t.Fatalf("dialog control should be reachable inside overlay: %+v", inside)
	}
	if resp.Overlay.OutsideCount == 0 {
		t.Fatal("expected outside controls to be counted")
	}
}

func TestDisabledControlReason(t *testing.T) {
	resp := scenarioResponse(t, "sim-disabled-submit")
	node := findNode(t, resp, "submit-create")
	if node.Reachable || node.InTabOrder {
		t.Fatal("disabled control must be excluded from tab order")
	}
	if node.Blockers[0].Code != model.ReasonControlDisabled {
		t.Fatalf("want control-disabled, got %+v", node.Blockers)
	}
}

func TestRemovedNodeReasonAndAlternative(t *testing.T) {
	resp := scenarioResponse(t, "sim-remove-row")
	node := findNode(t, resp, "row-view-2")
	if node.Reachable {
		t.Fatal("removed node must be unreachable")
	}
	if node.Blockers[0].Code != model.ReasonNodeRemoved {
		t.Fatalf("want node-removed, got %+v", node.Blockers)
	}
	if len(node.Alternatives) == 0 || node.Alternatives[0].Kind != "recreate-node" {
		t.Fatalf("want recreate-node alternative, got %+v", node.Alternatives)
	}
}

func TestPinnedAnchorKeptAcrossRecalculation(t *testing.T) {
	resp := scenarioResponse(t, "sim-advanced-open")
	if resp.Anchor.NodeID != "search" {
		t.Fatalf("anchor changed unexpectedly: %s", resp.Anchor.NodeID)
	}
	for i, scenario := range sim.Scenarios() {
		if scenario.ReqID != "sim-modal-open" {
			continue
		}
		req := sim.BuildRequest(i, scenario)
		req.PinnedID = "search"
		pinned := analyzer.Analyze(req)
		if pinned.Anchor.NodeID != "search" || !pinned.Anchor.Pinned {
			t.Fatalf("pinned node must survive recalculation: %+v", pinned.Anchor)
		}
	}
}

func TestDeterministicAnalysis(t *testing.T) {
	first := scenarioResponse(t, "sim-baseline")
	second := scenarioResponse(t, "sim-baseline")
	if len(first.TabOrder) != len(second.TabOrder) {
		t.Fatal("tab order length differs across runs")
	}
	for i := range first.TabOrder {
		if first.TabOrder[i].NodeID != second.TabOrder[i].NodeID ||
			first.TabOrder[i].Order != second.TabOrder[i].Order {
			t.Fatalf("nondeterministic tab order at %d", i)
		}
	}
}

func TestOverlayPathChainIsScoped(t *testing.T) {
	resp := scenarioResponse(t, "sim-modal-open")
	inside := findNode(t, resp, "dlg-confirm")
	if len(inside.Path) == 0 {
		t.Fatal("overlay control should have a focus path")
	}
	for _, label := range inside.Path {
		if label == "搜索任务" || label == "查看任务 #1001" {
			t.Fatalf("overlay path must not include trapped outside controls: %v", inside.Path)
		}
	}
	outside := findNode(t, resp, "search")
	if len(outside.Path) != 0 {
		t.Fatalf("trapped outside control must have no reachable path, got %v", outside.Path)
	}
}
