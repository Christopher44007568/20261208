package service

import (
	"testing"

	"auditcanvas/internal/domain"
)

// TestDiffVersionsPreservesSelection 两版本关系对比无状态，可保留当前选择。
func TestDiffVersionsPreservesSelection(t *testing.T) {
	svc := newTestService()

	if _, err := svc.AddEvidenceVersion("e-0001", AddVersionInput{Content: "审批单 v2"}); err != nil {
		t.Fatalf("追加版本失败: %v", err)
	}
	// 在新版本上建立反驳关系（支持与反驳并存）
	if _, err := svc.CreateRelation(RelationInput{
		FindingID: "f-0001", EvidenceID: "e-0001",
		Type: domain.RelationRefute, Entry: "canvas",
	}); err != nil {
		t.Fatalf("创建新版本关系失败: %v", err)
	}

	diff, err := svc.DiffVersions("e-0001", 1, 2)
	if err != nil {
		t.Fatalf("版本对比失败: %v", err)
	}
	if diff.FromVersion != 1 || diff.ToVersion != 2 {
		t.Fatalf("版本号异常: %+v", diff)
	}
	if diff.SupportCount[1] != 1 || diff.RefuteCount[1] != 0 {
		t.Fatalf("v1 统计错误: %+v", diff)
	}
	if diff.RefuteCount[2] != 1 {
		t.Fatalf("v2 应分别统计反驳关系: %+v", diff)
	}
	var added int
	for _, c := range diff.Changes {
		if c.Change == "added" && c.ToType == domain.RelationRefute {
			added++
		}
	}
	if added != 1 {
		t.Fatalf("应识别出新版本新增的反驳关系，实际变更 %+v", diff.Changes)
	}

	// 对比计算不改变任何存储状态，调用前后画布一致
	before := len(svc.Canvas().Relations)
	_, _ = svc.DiffVersions("e-0001", 1, 2)
	if after := len(svc.Canvas().Relations); after != before {
		t.Fatalf("版本对比必须无状态，关系数 %d -> %d", before, after)
	}

	if _, err := svc.DiffVersions("e-0001", 1, 99); err != ErrInvalidVersion {
		t.Fatalf("期望 ErrInvalidVersion，实际 %v", err)
	}
}

// TestIngestTestResult Go 测试端点回传带版本标记的结构化结果。
func TestIngestTestResult(t *testing.T) {
	svc := newTestService()

	ev, rels, err := svc.IngestTestResult(TestResult{
		TestRunID:  "run-local-001",
		EvidenceID: "e-0001",
		Content:    "审批单测试回传 v2",
		Source:     "go-test-endpoint",
		Tag:        "local-test-20261208",
		Relations: []TestRelation{
			{FindingID: "f-0001", Type: domain.RelationSupport, Note: "自动化校验通过"},
			{FindingID: "f-0001", Type: domain.RelationRefute, Note: "发现矛盾流水"},
		},
	})
	if err != nil {
		t.Fatalf("回传测试结果失败: %v", err)
	}
	if ev.CurrentVersion != 2 {
		t.Fatalf("应生成 v2，实际 %d", ev.CurrentVersion)
	}
	last := ev.Versions[1]
	if last.TestRunID != "run-local-001" || last.Hash == "" {
		t.Fatalf("新版本必须带测试运行标记与哈希: %+v", last)
	}
	if len(rels) != 2 {
		t.Fatalf("应回传两条关系（支持/反驳并存），实际 %d", len(rels))
	}
	for _, r := range rels {
		if r.EvidenceVer != 2 || r.SourceEntry != "test-endpoint" {
			t.Fatalf("回传关系必须绑定新版本并标记测试端点: %+v", r)
		}
	}

	// 版本更新只影响关联结论：f-0001 进入待复核，f-0002 不受影响
	if svc.store.Findings["f-0001"].Status != domain.FindingInReview {
		t.Fatal("关联结论应进入待复核")
	}
	if svc.store.Findings["f-0002"].Status != domain.FindingPassed {
		t.Fatal("非关联结论不应受测试回传影响")
	}
	// 旧结论不能自动重新通过
	if _, err := svc.ApproveFinding("f-0001"); err == nil {
		t.Fatal("存在反驳关系且结论已失效时不应允许通过")
	}
}
