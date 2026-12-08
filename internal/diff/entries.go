package diff

import (
	"fmt"
	"strings"

	"fpdebug/internal/model"
)

func (bd *builder) anchorDiff(a, b model.AnalyzeResponse) {
	if a.Anchor.NodeID == b.Anchor.NodeID {
		return
	}
	bd.add("anchor", "anchor-changed", "change", b.Anchor.NodeID, b.Anchor.Label,
		a.Anchor.Label+"（current）", b.Anchor.Label+"（current）",
		"重算后锚点变化；固定节点在动态更新中保持，其他更新不抢焦点。",
		Source{Side: "b", Description: "焦点调试操作：固定/取消固定或切换当前节点（非页面 DOM 变更）",
			RecordID: b.RecordID, RequestID: b.RequestID})
}

func (bd *builder) stackDiff(a, b model.AnalyzeResponse) {
	if len(b.BackStack) <= len(a.BackStack) {
		return
	}
	top := b.BackStack[len(b.BackStack)-1]
	bd.add("stack", "stack-pushed", "info", top.NodeID, top.Label,
		fmt.Sprintf("返回栈深度 %d", len(a.BackStack)),
		fmt.Sprintf("返回栈深度 %d", len(b.BackStack)),
		"新弹层打开，触发元素被压入返回栈，关闭弹层时焦点回到该元素。",
		changeSource(b, model.ReasonOverlayTrap, top.NodeID, top.Label))
}

func (bd *builder) overlayDiff(a, b model.AnalyzeResponse) {
	if a.Overlay.Active == b.Overlay.Active && a.Overlay.OverlayID == b.Overlay.OverlayID {
		return
	}
	switch {
	case !a.Overlay.Active && b.Overlay.Active:
		bd.add("overlay", "overlay-opened", "blocker", b.Overlay.OverlayID, b.Overlay.Label,
			noActiveOverlay, "活动弹层："+b.Overlay.Label,
			"焦点陷阱生效，Tab 被限制在弹层边界内，边界外控件标记 overlay-trap。",
			changeSource(b, model.ReasonOverlayTrap, b.Overlay.OverlayID, b.Overlay.Label))
	case a.Overlay.Active && !b.Overlay.Active:
		bd.add("overlay", "overlay-closed", "info", a.Overlay.OverlayID, a.Overlay.Label,
			"活动弹层："+a.Overlay.Label, noActiveOverlay,
			"弹层关闭，焦点边界解除，页面控件恢复可达。",
			changeSource(b, model.ReasonOverlayTrap, a.Overlay.OverlayID, a.Overlay.Label))
	default:
		bd.add("overlay", "overlay-scope-changed", "change", b.Overlay.OverlayID, b.Overlay.Label,
			a.Overlay.Label, b.Overlay.Label,
			"活动弹层切换，焦点边界范围随之重算。",
			changeSource(b, model.ReasonOverlayTrap, b.Overlay.OverlayID, b.Overlay.Label))
	}
}

const noActiveOverlay = "无活动弹层"

func (bd *builder) tabDiffs(a, b model.AnalyzeResponse, aTab, bTab map[string]model.TabNode) {
	// Stable iteration over the union of ids.
	ids := orderedUnion(aTab, bTab)
	for _, id := range ids {
		ta, inA := aTab[id]
		tb, inB := bTab[id]
		label := firstLabel(tb.Label, ta.Label)
		switch {
		case !inA && inB:
			bd.add("tab-order", "tab-added", "info", id, label, "不在 Tab 序列",
				fmt.Sprintf("Tab #%d", tb.Order),
				"该控件进入 Tab 序列（取消隐藏/启用/弹层打开）。",
				nodeOrChangeSource(b, id, label))
		case inA && !inB:
			if removedFromDOM(b, id) {
				bd.add("tab-order", "tab-removed", "blocker", id, label,
					fmt.Sprintf("Tab #%d", ta.Order), "节点已移除",
					"控件随节点删除离开 Tab 序列，需要重新创建后才能到达。",
					changeSource(b, model.ReasonNodeRemoved, id, label))
			} else {
				bd.add("tab-order", "tab-removed", "blocker", id, label,
					fmt.Sprintf("Tab #%d", ta.Order), "不在 Tab 序列",
					"控件被隐藏、禁用或移出焦点序列。",
					nodeOrChangeSource(b, id, label))
			}
		case inA && inB && ta.Order != tb.Order:
			bd.add("tab-order", "tab-reordered", "change", id, label,
				fmt.Sprintf("Tab #%d", ta.Order), fmt.Sprintf("Tab #%d", tb.Order),
				"Tab 顺序位置变化（positive tabindex 或 DOM 顺序调整）。",
				nodeSource(b, id, label))
		}
	}
}

func (bd *builder) pathDiffs(a, b model.AnalyzeResponse, aNodes, bNodes map[string]model.NodeResult) {
	ids := orderedUnionNodes(aNodes, bNodes)
	for _, id := range ids {
		na, inA := aNodes[id]
		nb, inB := bNodes[id]
		label := firstLabel(nb.Label, na.Label)
		switch {
		case inA && inB && hasReason(nb, model.ReasonNodeRemoved):
			bd.add("path", "node-removed", "blocker", id, label,
				pathText(na.Path), "节点已从 DOM 移除",
				"动态更新删除了该节点；替代入口：重新触发创建该节点的操作。",
				changeSource(b, model.ReasonNodeRemoved, id, label))
		case !inA && inB && nb.Reachable:
			bd.add("path", "reachability-restored", "info", id, label, "不可达", "可达",
				"焦点可达性发生翻转；路径与阻断原因已在结果中重算。",
				nodeOrChangeSource(b, id, label))
		case inA && !inB:
			bd.add("path", "node-removed", "blocker", id, label,
				pathText(na.Path), "节点已从 DOM 移除",
				"动态更新删除了该节点；替代入口：重新触发创建该节点的操作。",
				changeSource(b, model.ReasonNodeRemoved, id, label))
		case inA && inB && na.Reachable && !nb.Reachable:
			bd.add("path", "reachability-blocked", "blocker", id, label, "可达", "不可达",
				"焦点可达性发生翻转；路径与阻断原因已在结果中重算。",
				nodeSource(b, id, label))
		case inA && inB && !na.Reachable && nb.Reachable:
			bd.add("path", "reachability-restored", "info", id, label, "不可达", "可达",
				"焦点可达性发生翻转；路径与阻断原因已在结果中重算。",
				nodeOrChangeSource(b, id, label))
		case inA && inB && nb.Reachable && na.Reachable &&
			!strings.EqualFold(strings.Join(na.Path, ">"), strings.Join(nb.Path, ">")):
			bd.add("path", "path-changed", "change", id, label,
				pathText(na.Path), pathText(nb.Path),
				"到达该节点的焦点路径链发生变化（动态重算）。",
				nodeSource(b, id, label))
		}
	}
}

func hasReason(node model.NodeResult, code string) bool {
	for _, blocker := range node.Blockers {
		if blocker.Code == code {
			return true
		}
	}
	return false
}

func (bd *builder) reasonDiffs(a, b model.AnalyzeResponse, aNodes, bNodes map[string]model.NodeResult) {
	ids := orderedUnionNodes(aNodes, bNodes)
	for _, id := range ids {
		na := aNodes[id]
		nb := bNodes[id]
		label := firstLabel(nb.Label, na.Label)
		reasonA := primaryReason(na)
		reasonB := primaryReason(nb)
		switch {
		case reasonA == "" && reasonB != "":
			bd.add("reason", "reason-added", "blocker", id, label, "无此限制", reasonB,
				"新增焦点限制："+reasonB, nodeOrChangeSource(b, id, label))
		case reasonA != "" && reasonB == "":
			bd.add("reason", "reason-cleared", "info", id, label, reasonA, "限制已解除",
				"焦点限制消失："+reasonA, nodeOrChangeSource(b, id, label))
		case reasonA != "" && reasonB != "" && reasonA != reasonB:
			bd.add("reason", "reason-changed", "change", id, label, reasonA, reasonB,
				"阻断原因发生变化，已重新给出具体原因。", nodeOrChangeSource(b, id, label))
		}
	}
}

func primaryReason(node model.NodeResult) string {
	if len(node.Blockers) == 0 {
		return ""
	}
	return node.Blockers[0].Message
}

func pathText(path []string) string {
	if len(path) == 0 {
		return "无焦点路径"
	}
	return strings.Join(path, " → ")
}

func removedFromDOM(b model.AnalyzeResponse, id string) bool {
	for _, node := range b.Nodes {
		if node.NodeID == id {
			for _, blocker := range node.Blockers {
				if blocker.Code == model.ReasonNodeRemoved {
					return true
				}
			}
		}
	}
	return false
}

func firstLabel(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func orderedUnion(a, b map[string]model.TabNode) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, node := range orderedTab(a) {
		if !seen[node.NodeID] {
			seen[node.NodeID] = true
			out = append(out, node.NodeID)
		}
	}
	for _, node := range orderedTab(b) {
		if !seen[node.NodeID] {
			seen[node.NodeID] = true
			out = append(out, node.NodeID)
		}
	}
	return out
}

func orderedTab(m map[string]model.TabNode) []model.TabNode {
	out := make([]model.TabNode, 0, len(m))
	for _, node := range m {
		out = append(out, node)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j-1].Order > out[j].Order; j-- {
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

func orderedUnionNodes(a, b map[string]model.NodeResult) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(m map[string]model.NodeResult) {
		ids := make([]string, 0, len(m))
		for id := range m {
			ids = append(ids, id)
		}
		sortStrings(ids)
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	add(a)
	add(b)
	return out
}

func sortStrings(in []string) {
	for i := 1; i < len(in); i++ {
		for j := i; j > 0 && in[j-1] > in[j]; j-- {
			in[j-1], in[j] = in[j], in[j-1]
		}
	}
}
