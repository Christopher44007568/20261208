package analyzer

import (
	"fpdebug/internal/model"
)

func buildNodeResults(nodes []model.SnapshotNode, verdict map[string]verdictInfo,
	tabIndex, scopeIndex map[string]int, tabNodes []model.TabNode) []model.NodeResult {

	out := make([]model.NodeResult, 0, len(nodes))
	for _, node := range nodes {
		info := verdict[node.ID]
		order, inOrder := tabIndex[node.ID]
		scope := scopeGlobal
		if _, ok := scopeIndex[node.ID]; ok && node.InOverlay != "" {
			scope = scopeOverlay
		}
		path := []string{}
		if info.reachable {
			if scope == scopeOverlay {
				path = append(path, overlayPathLabels(tabNodes, node.InOverlay, node.ID)...)
			} else {
				path = append(path, globalPathLabels(tabNodes, node.ID)...)
			}
		}
		out = append(out, model.NodeResult{
			NodeID: node.ID, Label: node.Label, Reachable: info.reachable,
			InTabOrder: inOrder, TabOrder: order, InScopeOrder: scopeIndex[node.ID],
			Scope:        scope,
			Path:         path,
			Blockers:     info.blockers,
			Alternatives: info.alternatives,
		})
	}
	return out
}

// globalPathLabels walks only globally reachable controls up to the target.
func globalPathLabels(tabNodes []model.TabNode, targetID string) []string {
	labels := make([]string, 0, len(tabNodes))
	for _, item := range tabNodes {
		if item.Scope == scopeOverlay || !item.Reachable {
			continue
		}
		labels = append(labels, item.Label)
		if item.NodeID == targetID {
			break
		}
	}
	return labels
}

// overlayPathLabels restricts the chain to controls inside the active trap.
func overlayPathLabels(tabNodes []model.TabNode, overlayID, targetID string) []string {
	labels := make([]string, 0, len(tabNodes))
	for _, item := range tabNodes {
		if item.Scope != scopeOverlay || !item.Reachable {
			continue
		}
		labels = append(labels, item.Label)
		if item.NodeID == targetID {
			break
		}
	}
	_ = overlayID
	return labels
}

func buildHidden(nodes []model.SnapshotNode, verdict map[string]verdictInfo) []model.HiddenControl {
	out := make([]model.HiddenControl, 0)
	for _, node := range nodes {
		info := verdict[node.ID]
		if info.reachable {
			continue
		}
		out = append(out, model.HiddenControl{
			NodeID: node.ID, Label: node.Label,
			Blockers: info.blockers, Alternatives: info.alternatives,
		})
	}
	return out
}

func buildBoundary(nodes []model.SnapshotNode, overlay *model.Overlay, verdict map[string]verdictInfo) model.OverlayBoundary {
	if overlay == nil {
		return model.OverlayBoundary{Active: false, InsideIDs: []string{}}
	}
	inside := make([]string, 0)
	outside := make([]string, 0)
	for _, node := range nodes {
		if !node.InDOM {
			continue
		}
		if node.InOverlay == overlay.ID {
			inside = append(inside, node.ID)
			continue
		}
		if node.Visible && !node.Disabled && !node.AriaDisabled {
			outside = append(outside, node.ID)
		}
	}
	sample := outside
	if len(sample) > 6 {
		sample = sample[:6]
	}
	return model.OverlayBoundary{
		Active: true, OverlayID: overlay.ID, Label: overlay.Label,
		InsideIDs: inside, OutsideCount: len(outside), OutsideSample: sample,
	}
}

func buildAnchor(req model.AnalyzeRequest, byID map[string]model.SnapshotNode,
	verdict map[string]verdictInfo, scopeIndex map[string]int) model.AnchorInfo {

	id := req.ActiveID
	pinned := false
	if req.PinnedID != "" {
		id = req.PinnedID
		pinned = true
	}
	label := id
	reachable := false
	if node, ok := byID[id]; ok {
		label = node.Label
		reachable = verdict[id].reachable
	}
	_ = scopeIndex
	return model.AnchorInfo{NodeID: id, Label: label, Pinned: pinned, Reachable: reachable}
}
func buildStats(nodes []model.SnapshotNode, verdict map[string]verdictInfo,
	tabNodes []model.TabNode, boundary model.OverlayBoundary) model.Stats {
	stats := model.Stats{Total: len(nodes), InTabOrder: len(tabNodes)}
	for _, node := range nodes {
		info := verdict[node.ID]
		if info.reachable {
			stats.Reachable++
		} else {
			stats.Blocked++
		}
		for _, code := range info.codes {
			if code == model.ReasonOverlayTrap {
				stats.OverlayBlocked++
			}
		}
	}
	stats.HiddenCount = stats.Blocked
	return stats
}
