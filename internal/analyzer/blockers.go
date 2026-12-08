package analyzer

import (
	"fmt"

	"fpdebug/internal/model"
)

// blockerOrder keeps reason codes deterministic across requests.
var blockerOrder = []string{
	model.ReasonNodeRemoved,
	model.ReasonHiddenAttr,
	model.ReasonDisplayNone,
	model.ReasonVisibilityHidden,
	model.ReasonZeroSize,
	model.ReasonInvisibleAncestor,
	model.ReasonControlDisabled,
	model.ReasonAriaDisabled,
	model.ReasonInert,
	model.ReasonTabindexNegative,
	model.ReasonOverlayTrap,
	model.ReasonNotInDOM,
}

func reasonMessage(node model.SnapshotNode, code string, overlayLabel string) string {
	name := node.Label
	switch code {
	case model.ReasonNodeRemoved, model.ReasonNotInDOM:
		return fmt.Sprintf("「%s」已从 DOM 移除（节点不存在），当前文档中找不到该控件", name)
	case model.ReasonHiddenAttr:
		return fmt.Sprintf("「%s」或其祖先带有 hidden 属性，浏览器不会将其纳入焦点序列", name)
	case model.ReasonDisplayNone:
		return fmt.Sprintf("「%s」或其祖先的计算样式为 display:none，控件不渲染且不可聚焦", name)
	case model.ReasonVisibilityHidden:
		return fmt.Sprintf("「%s」的计算样式为 visibility:hidden，控件可见性被关闭，无法获得焦点", name)
	case model.ReasonZeroSize:
		return fmt.Sprintf("「%s」渲染尺寸为 0×0（被折叠或宽高为 0），没有可聚焦区域", name)
	case model.ReasonInvisibleAncestor:
		return fmt.Sprintf("「%s」被祖先容器 %s 隐藏，子树整体不参与焦点导航", name, node.AncestorHidden)
	case model.ReasonControlDisabled:
		return fmt.Sprintf("「%s」带有 disabled 属性，禁用控件不响应焦点与输入", name)
	case model.ReasonAriaDisabled:
		return fmt.Sprintf("「%s」带有 aria-disabled=true，语义上被禁用，键盘导航跳过该控件", name)
	case model.ReasonInert:
		return fmt.Sprintf("「%s」位于 inert 子树中，整个子树被移出 Tab 序列且不可聚焦", name)
	case model.ReasonTabindexNegative:
		return fmt.Sprintf("「%s」显式设置了 tabindex=%d，键盘 Tab 无法到达（仅脚本 .focus() 可聚焦）", name, node.TabIndex)
	case model.ReasonOverlayTrap:
		return fmt.Sprintf("「%s」在活动弹层「%s」的焦点边界之外，焦点陷阱生效时 Tab 被限制在弹层内", name, overlayLabel)
	default:
		return fmt.Sprintf("「%s」当前不可聚焦（%s）", name, code)
	}
}

// rawBlockers returns the blocker codes that apply to a node, in priority order.
func rawBlockers(node model.SnapshotNode, activeOverlay *model.Overlay) []string {
	codes := make([]string, 0, 4)
	add := func(ok bool, code string) {
		if ok {
			codes = append(codes, code)
		}
	}
	add(!node.InDOM, model.ReasonNodeRemoved)
	add(node.HiddenAttr, model.ReasonHiddenAttr)
	add(node.DisplayNone, model.ReasonDisplayNone)
	add(node.VisHidden, model.ReasonVisibilityHidden)
	add(node.ZeroSize, model.ReasonZeroSize)
	add(node.AncestorHidden != "" && !node.HiddenAttr && !node.DisplayNone, model.ReasonInvisibleAncestor)
	add(node.Disabled, model.ReasonControlDisabled)
	add(node.AriaDisabled, model.ReasonAriaDisabled)
	add(node.Inert || node.InertAncestor, model.ReasonInert)
	add(node.HasTabIndex && node.TabIndex < 0, model.ReasonTabindexNegative)
	if activeOverlay != nil && activeOverlay.Modal && node.InOverlay != activeOverlay.ID {
		add(node.InDOM, model.ReasonOverlayTrap)
	}

	seen := map[string]bool{}
	ordered := make([]string, 0, len(codes))
	for _, code := range blockerOrder {
		for _, got := range codes {
			if got == code && !seen[got] {
				seen[got] = true
				ordered = append(ordered, got)
			}
		}
	}
	return ordered
}

func toBlockers(node model.SnapshotNode, codes []string, changeSource map[string]string, overlayLabel string) []model.Blocker {
	out := make([]model.Blocker, 0, len(codes))
	for _, code := range codes {
		out = append(out, model.Blocker{
			Code:     code,
			Message:  reasonMessage(node, code, overlayLabel),
			SourceID: changeSource[code],
		})
	}
	return out
}
