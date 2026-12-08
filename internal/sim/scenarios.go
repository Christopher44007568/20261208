package sim

import "fpdebug/internal/model"

// Scenarios returns the reproducible suite used for concurrency verification.
func Scenarios() []Scenario {
	return []Scenario{
		{
			Name: "baseline-hidden-target", Label: "baseline-closed",
			ReqID: "sim-baseline", Target: "adv-tags", Anchor: "search",
			WantReachable: false, WantBlocker: model.ReasonHiddenAttr,
			Build: func(req model.AnalyzeRequest) model.AnalyzeRequest {
				req.MutationLabel = "baseline-closed"
				return req
			},
		},
		{
			Name: "reveal-advanced", Label: "reveal-advanced",
			ReqID: "sim-advanced-open", Target: "adv-tags", Anchor: "search",
			WantReachable: true,
			Build: func(req model.AnalyzeRequest) model.AnalyzeRequest {
				req.MutationLabel = "reveal-advanced"
				req.Changes = []model.ChangeRecord{{
					ID: "chg-reveal-advanced", Kind: "attr-changed",
					TargetID: "region-advanced", Selector: "#advanced-panel",
					Description: "变更记录 chg-reveal-advanced：移除 #advanced-panel 的 hidden，高级选项展开",
				}}
				for _, id := range []string{"adv-checkbox", "adv-date", "adv-tags"} {
					n := findNode(req.Nodes, id)
					n.HiddenAttr = false
					n.Visible = true
					n.AncestorHidden = ""
				}
				return req
			},
		},
		{
			Name: "modal-trap-outside", Label: "open-modal",
			ReqID: "sim-modal-open", Target: "row-view-1", Anchor: "dlg-name",
			WantReachable: false, WantBlocker: model.ReasonOverlayTrap,
			Build: func(req model.AnalyzeRequest) model.AnalyzeRequest {
				req.MutationLabel = "open-modal"
				req.ActiveID = "dlg-name"
				req.Overlays = []model.Overlay{{
					ID: "overlay-new", Label: "新建任务", Modal: true, Open: true,
					Selector: "#new-task-dialog",
				}}
				req.BackStack = []model.StackEntry{{NodeID: "btn-new", Label: "新建任务"}}
				req.Changes = []model.ChangeRecord{{
					ID: "chg-modal-open", Kind: "overlay-opened", TargetID: "overlay-new",
					Selector:    "#new-task-dialog",
					Description: "变更记录 chg-modal-open：打开弹层「新建任务」，焦点陷阱生效",
				}}
				for _, id := range []string{"dlg-name", "dlg-cancel", "dlg-confirm"} {
					n := findNode(req.Nodes, id)
					n.HiddenAttr = false
					n.Visible = true
					n.AncestorHidden = ""
				}
				return req
			},
		},
		{
			Name: "modal-trap-inside", Label: "open-modal-inside-target",
			ReqID: "sim-modal-inside", Target: "dlg-confirm", Anchor: "dlg-name",
			WantReachable: true,
			Build: func(req model.AnalyzeRequest) model.AnalyzeRequest {
				req = Scenarios()[2].Build(req)
				req.MutationLabel = "open-modal-inside-target"
				req.RequestID = "sim-modal-inside"
				return req
			},
		},
		{
			Name: "dynamic-add-row", Label: "add-task-row",
			ReqID: "sim-add-row", Target: "row-view-3", Anchor: "search",
			WantReachable: true,
			Build: func(req model.AnalyzeRequest) model.AnalyzeRequest {
				req.MutationLabel = "add-task-row"
				req.Changes = []model.ChangeRecord{{
					ID: "chg-add-row", Kind: "node-inserted", TargetID: "row-view-3",
					Selector:    "#task-row-1003",
					Description: "变更记录 chg-add-row：新增任务行，row-view-3 进入 Tab 序列",
				}}
				return req
			},
		},
		{
			Name: "dynamic-remove-row", Label: "remove-task-row",
			ReqID: "sim-remove-row", Target: "row-view-2", Anchor: "search",
			WantReachable: false, WantBlocker: model.ReasonNodeRemoved,
			Build: func(req model.AnalyzeRequest) model.AnalyzeRequest {
				req.MutationLabel = "remove-task-row"
				req.Changes = []model.ChangeRecord{{
					ID: "chg-remove-row", Kind: "node-removed", TargetID: "row-view-2",
					Selector:    "#task-row-1002",
					Description: "变更记录 chg-remove-row：删除任务行 #1002，row-view-2 从 DOM 移除",
				}}
				n := findNode(req.Nodes, "row-view-2")
				n.InDOM = false
				n.Visible = false
				return req
			},
		},
		{
			Name: "disabled-submit-reason", Label: "disabled-submit",
			ReqID: "sim-disabled-submit", Target: "submit-create", Anchor: "search",
			WantReachable: false, WantBlocker: model.ReasonControlDisabled,
			Build: func(req model.AnalyzeRequest) model.AnalyzeRequest {
				req.MutationLabel = "disabled-submit"
				req.Changes = []model.ChangeRecord{{
					ID: "chg-submit-disabled", Kind: "control-disabled", TargetID: "submit-create",
					Selector:    "#submit-create",
					Description: "变更记录 chg-submit-disabled：前置必填项未完成，提交按钮保持 disabled",
				}}
				return req
			},
		},
	}
}

// BuildRequest renders one scenario as an independent analyze request.
func BuildRequest(index int, scenario Scenario) model.AnalyzeRequest {
	req := baseRequest()
	req.RequestID = scenario.ReqID
	req.RequestedTarget = scenario.Target
	req = scenario.Build(req)
	req.ClientSeq = index + 1
	return req
}
