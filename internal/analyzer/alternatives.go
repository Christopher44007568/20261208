package analyzer

import (
	"fmt"

	"fpdebug/internal/model"
)

// alternativeFor maps a concrete blocker code to an actionable entry point.
func alternativeFor(node model.SnapshotNode, codes []string, activeOverlay *model.Overlay, byID map[string]model.SnapshotNode) []model.AlternativeEntry {
	result := make([]model.AlternativeEntry, 0, 2)
	push := func(kind, targetID, label, desc string, steps []string) {
		result = append(result, model.AlternativeEntry{
			Kind: kind, TargetID: targetID, Label: label,
			Description: desc, Steps: steps,
		})
	}
	for _, code := range codes {
		switch code {
		case model.ReasonHiddenAttr, model.ReasonDisplayNone,
			model.ReasonVisibilityHidden, model.ReasonZeroSize,
			model.ReasonInvisibleAncestor:
			if target := findToggleFor(node, byID); target != "" {
				push("expand-control", target, labelOf(target, byID),
					fmt.Sprintf("先展开隐藏「%s」的容器，再用 Tab 进入该控件", node.Label),
					[]string{
						"把焦点移动到展开/折叠开关：" + labelOf(target, byID),
						"按 Enter 或 Space 展开容器",
						"重新按 Tab，目标控件将进入焦点序列",
					})
			} else {
				push("script-focus", node.ID, node.Label,
					"容器无法通过键盘展开，可在移除 hidden 样式后调用 element.focus()",
					[]string{"移除隐藏属性/样式", "调用 " + node.ID + ".focus()", "确认焦点已落在目标控件"})
			}
		case model.ReasonControlDisabled, model.ReasonAriaDisabled:
			push("enable-prerequisite", node.ID, node.Label,
				fmt.Sprintf("「%s」被禁用，先完成前置必填项使其变为可用", node.Label),
				[]string{"检查表单中未填写的必填项", "补全前置输入并通过校验", "控件启用后再用 Tab 到达"})
		case model.ReasonInert:
			push("remove-inert", node.ID, node.Label,
				"节点处于 inert 子树，移除 inert 属性即可恢复焦点",
				[]string{"在父容器上去掉 inert 属性", "重新计算 Tab 序列", "用 Tab 进入目标控件"})
		case model.ReasonTabindexNegative:
			push("script-focus", node.ID, node.Label,
				"tabindex=-1 的控件可用脚本聚焦，或改为 tabindex=0 纳入键盘序列",
				[]string{"调用 " + node.ID + ".focus() 直接聚焦", "或把 tabindex 调整为 0", "之后即可用 Tab 到达"})
		case model.ReasonOverlayTrap:
			if activeOverlay != nil {
				push("overlay-exit", activeOverlay.ID, activeOverlay.Label,
					fmt.Sprintf("先关闭活动弹层「%s」解除焦点陷阱，页面控件重新可达", activeOverlay.Label),
					[]string{
						"在弹层内按 Tab 找到关闭/取消按钮",
						"按 Enter 关闭弹层（或按 Esc）",
						"焦点返回触发元素后，再 Tab 到「" + node.Label + "」",
					})
			}
		case model.ReasonNodeRemoved, model.ReasonNotInDOM:
			push("recreate-node", node.ID, node.Label,
				"节点已从文档移除，需要先通过对应操作重新创建它",
				[]string{"触发会重新插入该节点的操作（如新增行/重新打开面板）", "等待 DOM 更新完成", "再按 Tab 到达重新出现的控件"})
		}
	}
	return dedupeAlternatives(result)
}

// findToggleFor looks for a sibling toggle control that can reveal the node.
func findToggleFor(node model.SnapshotNode, byID map[string]model.SnapshotNode) string {
	for id, candidate := range byID {
		if candidate.InDOM && candidate.Visible && !candidate.Disabled && isToggle(candidate) {
			if sameRegion(id, node.ID) {
				return id
			}
		}
	}
	return ""
}

func isToggle(node model.SnapshotNode) bool {
	switch node.ID {
	case "btn-advanced-toggle":
		return true
	}
	return node.Role == "button" && containsAny(node.Label, "展开", "高级", "显示")
}

func sameRegion(a, b string) bool {
	regionOf := func(id string) string {
		if id == "btn-advanced-toggle" {
			return "advanced"
		}
		for _, prefix := range []string{"adv-"} {
			if len(id) >= len(prefix) && id[:len(prefix)] == prefix {
				return "advanced"
			}
		}
		return ""
	}
	return regionOf(a) == regionOf(b) && regionOf(a) != ""
}

func containsAny(s string, parts ...string) bool {
	for _, part := range parts {
		if len(part) > 0 && indexOf(s, part) >= 0 {
			return true
		}
	}
	return false
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func labelOf(id string, byID map[string]model.SnapshotNode) string {
	if node, ok := byID[id]; ok {
		return node.Label
	}
	return id
}

func dedupeAlternatives(in []model.AlternativeEntry) []model.AlternativeEntry {
	seen := map[string]bool{}
	out := make([]model.AlternativeEntry, 0, len(in))
	for _, item := range in {
		key := item.Kind + "|" + item.TargetID
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item)
	}
	return out
}
