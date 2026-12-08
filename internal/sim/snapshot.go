package sim

import "fpdebug/internal/model"

// Scenario identifies one reproducible focus-debug situation.
type Scenario struct {
	Name          string
	Label         string
	ReqID         string
	Target        string
	Anchor        string
	WantReachable bool
	WantBlocker   string
	Build         func(base model.AnalyzeRequest) model.AnalyzeRequest
}

const title = "任务协同台（焦点调试演示）"

// baseNodes mirrors web/index.html. Each node carries the exact state a
// browser would report, so the Go analyzer stays the single source of truth.
func baseNodes() []model.SnapshotNode {
	return []model.SnapshotNode{
		navNode("nav-tasks", "任务列表", 1),
		navNode("nav-settings", "设置", 2),
		inputNode("search", "搜索任务", 3),
		selectNode("filter", "状态筛选", 4),
		buttonNode("btn-new", "新建任务", 5),
		buttonNode("row-view-1", "查看任务 #1001", 6),
		buttonNode("row-view-2", "查看任务 #1002", 7),
		inputNode("title-input", "任务标题", 8),
		selectNode("priority", "优先级", 9),
		buttonNode("btn-advanced-toggle", "展开高级选项", 10),
		advancedNode("adv-checkbox", "到期提醒", 11),
		advancedNode("adv-date", "截止日期", 12),
		advancedNode("adv-tags", "标签", 13),
		buttonNode("row-view-3", "查看任务 #1003", 14),
		dialogNode("dlg-name", "新任务名称", 15),
		dialogNode("dlg-cancel", "取消", 16),
		dialogNode("dlg-confirm", "创建", 17),
		submitNode("submit-create", "提交创建", 18),
	}
}

func navNode(id, label string, order int) model.SnapshotNode {
	return node(id, label, "a", "link", order)
}

func inputNode(id, label string, order int) model.SnapshotNode {
	return node(id, label, "input", "textbox", order)
}

func selectNode(id, label string, order int) model.SnapshotNode {
	return node(id, label, "select", "combobox", order)
}

func buttonNode(id, label string, order int) model.SnapshotNode {
	return node(id, label, "button", "button", order)
}

func node(id, label, tag, role string, order int) model.SnapshotNode {
	return model.SnapshotNode{
		ID: id, Label: label, TagName: tag, Role: role,
		TabIndex: 0, HasTabIndex: true, DOMOrder: order,
		InDOM: true, Visible: true, Selector: "#" + id,
	}
}

func advancedNode(id, label string, order int) model.SnapshotNode {
	n := inputNode(id, label, order)
	n.HiddenAttr = true
	n.Visible = false
	n.AncestorHidden = "#advanced-panel"
	return n
}

func dialogNode(id, label string, order int) model.SnapshotNode {
	n := inputNode(id, label, order)
	if id == "dlg-cancel" || id == "dlg-confirm" {
		n.TagName = "button"
		n.Role = "button"
	}
	n.InOverlay = "overlay-new"
	n.Visible = false
	n.HiddenAttr = true
	n.AncestorHidden = "#new-task-dialog"
	return n
}

func submitNode(id, label string, order int) model.SnapshotNode {
	n := buttonNode(id, label, order)
	n.Disabled = true
	return n
}

func baseRequest() model.AnalyzeRequest {
	return model.AnalyzeRequest{
		SchemaVersion: "fpdebug/v1",
		BatchID:       "focus-sim-demo",
		Title:         title,
		ClientSeq:     1,
		ActiveID:      "search",
		Nodes:         baseNodes(),
		BackStack:     []model.StackEntry{},
	}
}

func findNode(nodes []model.SnapshotNode, id string) *model.SnapshotNode {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
	}
	return nil
}
