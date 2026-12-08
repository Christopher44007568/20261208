package dqrulebench

import "fmt"

func scenarioDeleteObject() ScenarioReport {
	steps := []string{
		"演练生成待确认项",
		"删除其原始对象",
		"尝试确认进入完成列表",
		"核对 409 与完成列表",
	}
	store, err := OpenStore("")
	if err != nil {
		return passScenario("删除对象阻断完成", "删除原始对象后确认被服务端拒绝且不进完成列表", steps, err.Error(), false)
	}
	bench := NewBench(store)
	_, _ = store.CreateRule(Rule{ID: "r_name_empty", Name: "姓名为空", Enabled: true, Operator: OpEmpty, Field: "name"})
	_, _ = store.AddSample(Sample{
		ID:     "s-del",
		Name:   "待确认删除样例",
		Object: DataObject{ID: "obj-del-1", Fields: map[string]any{}},
	})
	run, err := bench.Rehearse(RehearseRequest{})
	if err != nil {
		return passScenario("删除对象阻断完成", "删除原始对象后确认被服务端拒绝且不进完成列表", steps, err.Error(), false)
	}
	if len(run.Pending) != 1 {
		return passScenario("删除对象阻断完成", "删除原始对象后确认被服务端拒绝且不进完成列表", steps,
			fmt.Sprintf("expected 1 pending item, got %d", len(run.Pending)), false)
	}
	rvID := run.Pending[0].ID
	objectID := run.Pending[0].ObjectID

	deleted := store.DeleteObject(objectID)
	invalidatedByDelete := bench.InvalidateObjects(objectID)

	_, confirmErr := bench.ConfirmReview(rvID)
	ae, ok := AsAPIError(confirmErr)
	confirmCode := ""
	invalidated := []string{}
	if ok {
		confirmCode = ae.Code
		if list, _ := ae.Details["invalidated"].([]string); list != nil {
			invalidated = list
		}
	}
	completed := bench.CompletedReviews()
	completedContains := false
	for _, item := range completed {
		if item.ID == rvID {
			completedContains = true
		}
	}
	pendingLeft := bench.ListReviews(ReviewPending)

	detail := fmt.Sprintf("confirmCode=%s invalidated=%s delete=%t deleteInvalidated=%s completed=%d pending=%d",
		confirmCode, bracket(invalidated), deleted, bracket(invalidatedByDelete), len(completed), len(pendingLeft))
	good := deleted && confirmCode == CodeSourceObjectDeleted &&
		len(invalidated) == 1 && invalidated[0] == rvID &&
		len(invalidatedByDelete) == 1 && invalidatedByDelete[0] == rvID &&
		!completedContains && len(completed) == 0 && len(pendingLeft) == 0
	return passScenario("删除对象阻断完成", "删除原始对象后确认被服务端拒绝且不进完成列表", steps, detail, good)
}

func scenarioCheckpoint() ScenarioReport {
	steps := []string{
		"首次演练得到任务 T1",
		"创建并恢复检查点",
		"查询 T1 应为 stale",
		"用 T1 再次执行应 409",
		"全新执行得到 T2",
	}
	store, err := OpenStore("")
	if err != nil {
		return passScenario("检查点身份换新", "恢复检查点使旧任务失效，旧身份被栅栏拒绝，新演练获得新身份", steps, err.Error(), false)
	}
	bench := NewBench(store)
	_, _ = store.CreateRule(Rule{ID: "r_status_blocked", Name: "状态黑名单", Enabled: true, Operator: OpEq, Field: "status", Params: map[string]any{"value": "blocked"}})
	_, _ = store.AddSample(Sample{
		ID:     "s-cp",
		Object: DataObject{ID: "obj-cp-1", Fields: map[string]any{"status": "active"}},
	})

	t1, err := bench.Rehearse(RehearseRequest{})
	if err != nil {
		return passScenario("检查点身份换新", "恢复检查点使旧任务失效，旧身份被栅栏拒绝，新演练获得新身份", steps, err.Error(), false)
	}
	oldID := t1.Run.ID

	cp := bench.CreateCheckpoint("history-checkpoint-1")
	restore, err := bench.RestoreCheckpoint(cp.ID)
	if err != nil {
		return passScenario("检查点身份换新", "恢复检查点使旧任务失效，旧身份被栅栏拒绝，新演练获得新身份", steps, err.Error(), false)
	}
	oldRun, _ := bench.GetRun(oldID)
	oldStatusStale := oldRun.Status == RunStale

	_, reErr := bench.Rehearse(RehearseRequest{RunID: oldID})
	ae, ok := AsAPIError(reErr)
	fenceCode := ""
	if ok {
		fenceCode = ae.Code
	}

	t2, err := bench.Rehearse(RehearseRequest{})
	if err != nil {
		return passScenario("检查点身份换新", "恢复检查点使旧任务失效，旧身份被栅栏拒绝，新演练获得新身份", steps, err.Error(), false)
	}
	newID := t2.Run.ID
	newGen := t2.Run.Gen

	detail := fmt.Sprintf("old=%s oldStatus=%t fence=%s new=%s gen=%d invalidated=%s",
		oldID, oldStatusStale, fenceCode, newID, newGen, bracket(restore.InvalidatedRuns))
	good := oldStatusStale && fenceCode == CodeStaleTaskIdentity &&
		newGen == 1 && newID != oldID &&
		len(restore.InvalidatedRuns) == 1 && restore.InvalidatedRuns[0] == oldID &&
		bench.CurrentGen() == 1
	return passScenario("检查点身份换新", "恢复检查点使旧任务失效，旧身份被栅栏拒绝，新演练获得新身份", steps, detail, good)
}
