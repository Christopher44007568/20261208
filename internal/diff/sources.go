package diff

import (
	"fmt"

	"fpdebug/internal/model"
)

// nodeSource attributes a diff to the independent concurrent response B,
// keeping every entry traceable even without an explicit DOM mutation.
func nodeSource(b model.AnalyzeResponse, nodeID, label string) Source {
	return Source{
		Side: "b", TargetID: nodeID, RecordID: b.RecordID, RequestID: b.RequestID,
		Description: fmt.Sprintf("并发调试结果 B（record=%s request=%s）中节点「%s」的独立响应",
			b.RecordID, b.RequestID, label),
	}
}

// changeSource prefers the mutation record that explains a blocker; it falls
// back to the node-level independent response when no mutation matches.
func changeSource(b model.AnalyzeResponse, reasonCode, nodeID, label string) Source {
	for _, change := range b.Changes {
		if changeExplains(change, reasonCode, nodeID) {
			return Source{
				Side: "b", ChangeID: change.ID, ChangeKind: change.Kind,
				TargetID: change.TargetID, Selector: change.Selector,
				Description: change.Description,
				RecordID:    b.RecordID, RequestID: b.RequestID,
			}
		}
	}
	return nodeSource(b, nodeID, label)
}

// nodeOrChangeSource uses a blocker-attached change when the node has one.
func nodeOrChangeSource(b model.AnalyzeResponse, nodeID, label string) Source {
	for _, node := range b.Nodes {
		if node.NodeID != nodeID || len(node.Blockers) == 0 {
			continue
		}
		for _, blocker := range node.Blockers {
			if blocker.SourceID != "" {
				for _, change := range b.Changes {
					if change.ID == blocker.SourceID {
						return Source{
							Side: "b", ChangeID: change.ID, ChangeKind: change.Kind,
							TargetID: change.TargetID, Selector: change.Selector,
							Description: change.Description,
							RecordID:    b.RecordID, RequestID: b.RequestID,
						}
					}
				}
			}
		}
	}
	if source, ok := sourceFromChanges(b, nodeID); ok {
		return source
	}
	return nodeSource(b, nodeID, label)
}

// sourceFromChanges finds a mutation that plausibly explains the node change
// even after the blocker has been cleared (e.g. hidden attribute removed).
func sourceFromChanges(b model.AnalyzeResponse, nodeID string) (Source, bool) {
	for _, change := range b.Changes {
		if change.Kind != "attr-changed" && change.Kind != "attr-revealed" &&
			change.Kind != "node-inserted" {
			continue
		}
		if change.TargetID == nodeID || relatedRegion(change.TargetID, nodeID) {
			return Source{
				Side: "b", ChangeID: change.ID, ChangeKind: change.Kind,
				TargetID: change.TargetID, Selector: change.Selector,
				Description: change.Description,
				RecordID:    b.RecordID, RequestID: b.RequestID,
			}, true
		}
	}
	return Source{}, false
}

func relatedRegion(targetID, nodeID string) bool {
	advanced := map[string]bool{
		"region-advanced": true, "adv-checkbox": true,
		"adv-date": true, "adv-tags": true,
	}
	return advanced[targetID] && advanced[nodeID]
}

func changeExplains(change model.ChangeRecord, reasonCode, nodeID string) bool {
	switch reasonCode {
	case model.ReasonOverlayTrap:
		return change.Kind == "overlay-opened" || change.Kind == "overlay-closed"
	case model.ReasonNodeRemoved:
		return change.Kind == "node-removed" && (change.TargetID == nodeID || change.TargetID == "")
	case model.ReasonHiddenAttr, model.ReasonDisplayNone:
		return change.Kind == "attr-changed"
	case model.ReasonControlDisabled:
		return change.Kind == "control-disabled"
	}
	return false
}
