package analyzer

import (
	"sort"

	"fpdebug/internal/model"
)

// Analyze computes the full focus-path debug response for one request.
// It is a pure function: identical input always yields identical output,
// which is what makes per-request replay byte-exact.
func Analyze(req model.AnalyzeRequest) model.AnalyzeResponse {
	byID := make(map[string]model.SnapshotNode, len(req.Nodes))
	for _, node := range req.Nodes {
		byID[node.ID] = node
	}

	activeOverlay := topmostOverlay(req.Overlays)
	overlayLabel := ""
	if activeOverlay != nil {
		overlayLabel = activeOverlay.Label
	}
	changeSource := sourceByReason(req.Changes)

	verdict := map[string]verdictInfo{}
	for _, node := range req.Nodes {
		codes := rawBlockers(node, activeOverlay)
		verdict[node.ID] = verdictInfo{
			codes:        codes,
			blockers:     toBlockers(node, codes, changeSource, overlayLabel),
			alternatives: alternativeFor(node, codes, activeOverlay, byID),
			reachable: node.InDOM && node.Visible && !node.Disabled && !node.AriaDisabled &&
				!(node.Inert || node.InertAncestor) && !(node.HasTabIndex && node.TabIndex < 0) &&
				len(filterOverlay(codes)) == 0,
		}
	}

	tabNodes := buildTabOrder(req.Nodes, verdict, activeOverlay)
	tabIndexByID := map[string]int{}
	scopeIndexByID := map[string]int{}
	for _, item := range tabNodes {
		tabIndexByID[item.NodeID] = item.Order
		if item.Scope == scopeGlobal {
			scopeIndexByID[item.NodeID] = item.Order
		}
	}
	scopeOrder := inScopeOrder(tabNodes)
	for order, id := range scopeOrder {
		scopeIndexByID[id] = order + 1
	}

	nodeResults := buildNodeResults(req.Nodes, verdict, tabIndexByID, scopeIndexByID, tabNodes)
	hiddenControls := buildHidden(req.Nodes, verdict)
	boundary := buildBoundary(req.Nodes, activeOverlay, verdict)
	anchor := buildAnchor(req, byID, verdict, scopeIndexByID)
	stats := buildStats(req.Nodes, verdict, tabNodes, boundary)

	return model.AnalyzeResponse{
		SchemaVersion: "fpdebug/v1",
		RequestID:     req.RequestID,
		BatchID:       req.BatchID,
		Title:         req.Title,
		MutationLabel: req.MutationLabel,
		ClientSeq:     req.ClientSeq,
		Anchor:        anchor,
		TabOrder:      tabNodes,
		Nodes:         nodeResults,
		Hidden:        hiddenControls,
		Overlay:       boundary,
		BackStack:     req.BackStack,
		Changes:       req.Changes,
		Stats:         stats,
	}
}

type verdictInfo struct {
	codes        []string
	blockers     []model.Blocker
	alternatives []model.AlternativeEntry
	reachable    bool
}

const scopeGlobal = "global"
const scopeOverlay = "overlay"

func topmostOverlay(overlays []model.Overlay) *model.Overlay {
	for i := len(overlays) - 1; i >= 0; i-- {
		if overlays[i].Open && overlays[i].Modal {
			return &overlays[i]
		}
	}
	return nil
}

// sourceByReason maps overlay/inert style changes onto blocker codes so every
// reason can be traced back to a concrete mutation record.
func sourceByReason(changes []model.ChangeRecord) map[string]string {
	out := map[string]string{}
	for _, change := range changes {
		switch change.Kind {
		case "overlay-opened", "overlay-closed":
			out[model.ReasonOverlayTrap] = change.ID
		case "attr-changed", "attr-revealed":
			out[model.ReasonHiddenAttr] = change.ID
			out[model.ReasonDisplayNone] = change.ID
			out[model.ReasonInvisibleAncestor] = change.ID
		case "node-removed":
			out[model.ReasonNodeRemoved] = change.ID
		case "control-disabled":
			out[model.ReasonControlDisabled] = change.ID
		}
	}
	return out
}

func filterOverlay(codes []string) []string {
	out := make([]string, 0, 1)
	for _, code := range codes {
		if code == model.ReasonOverlayTrap {
			out = append(out, code)
		}
	}
	return out
}

// buildTabOrder keeps every natively tabbable control in one global sequence
// (matching real Tab numbering) and additionally exposes the in-scope order
// used inside an active modal. Overlay-trapped nodes stay in the global list
// but are flagged unreachable with the overlay-trap reason.
func buildTabOrder(nodes []model.SnapshotNode, verdict map[string]verdictInfo, overlay *model.Overlay) []model.TabNode {
	candidates := make([]model.SnapshotNode, 0, len(nodes))
	for _, node := range nodes {
		if !node.InDOM || !node.Visible || node.Disabled || node.AriaDisabled ||
			node.Inert || node.InertAncestor || (node.HasTabIndex && node.TabIndex < 0) {
			continue
		}
		candidates = append(candidates, node)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		ap := a.HasTabIndex && a.TabIndex > 0
		bp := b.HasTabIndex && b.TabIndex > 0
		if ap != bp {
			return ap
		}
		if ap && bp && a.TabIndex != b.TabIndex {
			return a.TabIndex < b.TabIndex
		}
		return a.DOMOrder < b.DOMOrder
	})

	out := make([]model.TabNode, 0, len(candidates))
	for order, node := range candidates {
		info := verdict[node.ID]
		scope := scopeGlobal
		if overlay != nil && node.InOverlay == overlay.ID {
			scope = scopeOverlay
		}
		out = append(out, model.TabNode{
			Order: order + 1, NodeID: node.ID, Label: node.Label,
			TabIndex: node.TabIndex, Reachable: info.reachable, Scope: scope,
			BlockerCodes: info.codes,
		})
	}
	return out
}

func inScopeOrder(tabNodes []model.TabNode) []string {
	ids := make([]string, 0, len(tabNodes))
	for _, item := range tabNodes {
		if item.Scope == scopeOverlay {
			ids = append(ids, item.NodeID)
		}
	}
	return ids
}
