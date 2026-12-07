package session

import (
	"errors"
	"testing"

	"ruledebugger/internal/engine"
)

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	graph := engine.SampleGraph(1)
	if err := graph.Compile(); err != nil {
		t.Fatal(err)
	}
	return NewManager(graph)
}

func TestStartAndStep(t *testing.T) {
	m := newTestManager(t)
	sess, trace, err := m.Start(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if sess.ID != 1 || len(trace.Steps) != 4 {
		t.Fatalf("初始任务异常: %+v", sess)
	}

	got, err := m.Step(1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cursor != 1 || got.PausedNodeID != "n_high_amount" {
		t.Fatalf("单步后状态错误: cursor=%d pause=%s", got.Cursor, got.PausedNodeID)
	}
}

func TestCanceledTaskCannotContinue(t *testing.T) {
	m := newTestManager(t)
	if _, _, err := m.Start(nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Cancel(1); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Step(1); !errors.Is(err, ErrTaskCanceled) {
		t.Fatalf("取消后单步应失败, 得到 %v", err)
	}
	if _, _, err := m.Replay(1, engine.SampleVariables()); !errors.Is(err, ErrTaskCanceled) {
		t.Fatalf("取消后重放应失败, 得到 %v", err)
	}
	if err := m.Cancel(1); err != nil {
		t.Fatalf("重复取消不应报错, 得到 %v", err)
	}
}

func TestVersionBumpInvalidatesOldTaskIDs(t *testing.T) {
	m := newTestManager(t)
	first, _, err := m.Start(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.BumpGraphVersion()

	if _, err := m.Get(first.ID); !errors.Is(err, ErrStaleVersion) {
		t.Fatalf("版本变化后旧编号应失效, 得到 %v", err)
	}
	if _, err := m.Step(first.ID); !errors.Is(err, ErrStaleVersion) {
		t.Fatalf("版本变化后旧编号不能单步, 得到 %v", err)
	}

	second, _, err := m.Start(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if second.ID <= first.ID {
		t.Fatalf("新任务编号必须递增且不重用: old=%d new=%d", first.ID, second.ID)
	}
	if second.GraphVersion != 2 {
		t.Fatalf("新任务应绑定版本 2, 得到 %d", second.GraphVersion)
	}
}

func TestReplayClearsCursorAndKeepsBreakpoints(t *testing.T) {
	m := newTestManager(t)
	sess, _, err := m.Start(nil, map[string]bool{"n_vip": true})
	if err != nil {
		t.Fatal(err)
	}
	if sess.PausedNodeID != "n_vip" || sess.Cursor != 2 {
		t.Fatalf("初始断点未生效: pause=%s cursor=%d", sess.PausedNodeID, sess.Cursor)
	}

	replayed, trace, err := m.Replay(sess.ID, map[string]any{"amount": 300.0, "vip": false})
	if err != nil {
		t.Fatal(err)
	}
	if replayed.Cursor != 0 {
		t.Fatalf("重放必须先清零旧高亮游标, 得到 %d", replayed.Cursor)
	}
	if !replayed.Breakpoints["n_vip"] {
		t.Fatal("重放后断点（暂停位置配置）应保留")
	}
	if trace.ResultNodeID != "n_result_none" {
		t.Fatalf("重放路径未重新生成: %s", trace.ResultNodeID)
	}
	if replayed.Variables["amount"] != 300.0 {
		t.Fatalf("重放变量未更新: %v", replayed.Variables)
	}
}

func TestReplayKeepsPauseWhenNodeStillOnPath(t *testing.T) {
	m := newTestManager(t)
	sess, _, err := m.Start(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Step(sess.ID); err != nil {
		t.Fatal(err)
	}
	if sess.PausedNodeID != "n_high_amount" {
		t.Fatalf("前置条件失败, pause=%s", sess.PausedNodeID)
	}

	replayed, _, err := m.Replay(sess.ID, map[string]any{"amount": 800.0, "vip": false})
	if err != nil {
		t.Fatal(err)
	}
	if replayed.PausedNodeID != "n_high_amount" {
		t.Fatalf("新路径仍含暂停节点时应保留暂停位置, 得到 %s", replayed.PausedNodeID)
	}
}

func TestOriginalDataNotMutated(t *testing.T) {
	m := newTestManager(t)
	graph := m.Graph()
	vars := engine.SampleVariables()
	sess, _, err := m.Start(vars, nil)
	if err != nil {
		t.Fatal(err)
	}
	sess.Variables["amount"] = 1.0
	if vars["amount"] != 1200.0 {
		t.Fatal("调用方变量映射被调试器修改")
	}
	if graph.Vars["amount"] != 1200.0 {
		t.Fatal("规则图内置数据被修改")
	}
	if _, _, err := m.Replay(sess.ID, map[string]any{"amount": 100.0, "vip": true}); err != nil {
		t.Fatal(err)
	}
	if graph.Vars["amount"] != 1200.0 {
		t.Fatal("重放修改了规则图原始数据")
	}
}

func TestUnknownTaskID(t *testing.T) {
	m := newTestManager(t)
	if _, err := m.Get(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("未知任务应返回 ErrNotFound, 得到 %v", err)
	}
}

func TestStepToFinishClearsPause(t *testing.T) {
	m := newTestManager(t)
	sess, _, err := m.Start(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	last := len(sess.Trace.Steps) - 1
	for i := 0; i < last; i++ {
		sess, err = m.Step(sess.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	if sess.Status != StatusFinished {
		t.Fatalf("终点状态应为 finished, 得到 %s", sess.Status)
	}
	if sess.Cursor != last || sess.PausedNodeID != "" {
		t.Fatalf("终点应清空暂停节点: cursor=%d pause=%q", sess.Cursor, sess.PausedNodeID)
	}
	if _, err := m.Step(sess.ID); !errors.Is(err, ErrTaskFinished) {
		t.Fatalf("结束后继续单步应报错, 得到 %v", err)
	}
}
