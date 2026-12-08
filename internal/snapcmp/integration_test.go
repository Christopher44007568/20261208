package snapcmp

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestFixtureBytesAreIdenticalOnEveryCall(t *testing.T) {
	svc := NewService()
	first := svc.FixtureBytes()
	for i := 0; i < 5; i++ {
		if !bytes.Equal(first, svc.FixtureBytes()) {
			t.Fatalf("第 %d 次返回的测试响应与首次不一致", i+1)
		}
	}
	var doc map[string]any
	if err := json.Unmarshal(first, &doc); err != nil {
		t.Fatalf("固定响应不是合法 JSON: %v", err)
	}
	if doc["kind"] != "page-state-snapshot-test-response" || doc["repeated"] != true {
		t.Fatalf("固定响应标识不正确: %+v", doc)
	}
	list, ok := doc["snapshots"].([]any)
	if !ok || len(list) != 2 {
		t.Fatalf("固定响应应包含一对快照，实际 %T", doc["snapshots"])
	}
}

func TestVersionGuardBeforeRerun(t *testing.T) {
	svc := NewService()
	if _, current, err := svc.CompareNow(FixtureVersion); err != nil || current != FixtureVersion {
		t.Fatalf("初始版本同步对比应通过: current=%s err=%v", current, err)
	}
	bumped := svc.BumpVersion()
	if bumped != "snapcmp-fixture-v2" || svc.CurrentVersion() != bumped {
		t.Fatalf("版本推进不正确: %s", bumped)
	}
	_, _, err := svc.CompareNow(FixtureVersion)
	var vc *VersionConflictError
	if !errors.As(err, &vc) {
		t.Fatalf("旧基线重新执行应返回版本冲突，实际 %v", err)
	}
	if vc.Base != FixtureVersion || vc.Current != bumped {
		t.Fatalf("冲突详情不正确: %+v", vc)
	}
	if _, _, err := svc.CompareNow(bumped); err != nil {
		t.Fatalf("按新版本重新执行应通过: %v", err)
	}
	if reset := svc.ResetVersion(); reset != FixtureVersion {
		t.Fatalf("重置版本应为 %s，实际 %s", FixtureVersion, reset)
	}
}

func TestRunSucceedsWithDiff(t *testing.T) {
	svc := NewService()
	svc.StageDelay = 2 * time.Millisecond
	run, err := svc.CreateRun(FixtureVersion)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	select {
	case <-run.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("任务超时未结束")
	}
	dto := run.DTO()
	if dto.Status != RunSucceeded || dto.Result == nil || dto.Result.ChangeCount == 0 {
		t.Fatalf("任务应成功并产出差异: %+v", dto)
	}
	if dto.Version != FixtureVersion {
		t.Fatalf("任务绑定版本应为 %s，实际 %s", FixtureVersion, dto.Version)
	}
}

func TestRunCanBeCanceledIndependently(t *testing.T) {
	svc := NewService()
	svc.StageDelay = 200 * time.Millisecond
	run, err := svc.CreateRun(FixtureVersion)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	if err := svc.CancelRun(run.id); err != nil {
		t.Fatalf("取消任务失败: %v", err)
	}
	select {
	case <-run.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("取消后任务未结束")
	}
	if dto := run.DTO(); dto.Status != RunCanceled {
		t.Fatalf("任务状态应为 canceled，实际 %s（stage=%s）", dto.Status, dto.Stage)
	}
	// 取消一个任务不影响再创建新任务。
	svc.StageDelay = 2 * time.Millisecond
	other, err := svc.CreateRun(FixtureVersion)
	if err != nil {
		t.Fatalf("取消后创建新任务失败: %v", err)
	}
	<-other.Done()
	if other.DTO().Status != RunSucceeded {
		t.Fatalf("新任务应独立成功，实际 %s", other.DTO().Status)
	}
	if err := svc.CancelRun("run-does-not-exist"); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("取消不存在的任务应返回 ErrRunNotFound，实际 %v", err)
	}
}

func TestCreateRunRejectsStaleBaseVersion(t *testing.T) {
	svc := NewService()
	svc.BumpVersion()
	_, err := svc.CreateRun(FixtureVersion)
	var vc *VersionConflictError
	if !errors.As(err, &vc) {
		t.Fatalf("旧基线创建任务应被版本守卫拒绝，实际 %v", err)
	}
}
