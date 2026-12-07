package service

import (
	"errors"
	"testing"

	"auditcanvas/internal/domain"
	"auditcanvas/internal/store"
)

func newTestService() *Service {
	return New(store.New())
}

// CreateRelationForTestFinding 建立一个不关联任何证据的发现，返回其 ID。
func (s *Service) CreateRelationForTestFinding() (string, error) {
	s.store.Lock()
	defer s.store.Unlock()
	id := s.store.NextID("f")
	s.store.Findings[id] = &domain.Finding{
		ID: id, Title: "无关发现", Description: "不关联被更新证据",
		Status: domain.FindingInReview, UpdatedAt: s.store.Now(), Revision: 1,
	}
	return id, nil
}

// TestVersionBumpOnlyAffectsLinkedFindings 证据版本更新只影响关联结论。
func TestVersionBumpOnlyAffectsLinkedFindings(t *testing.T) {
	svc := newTestService()

	// 新建一个与任何证据无关的发现
	other, err := svc.CreateRelationForTestFinding()
	if err != nil {
		t.Fatalf("准备数据失败: %v", err)
	}

	if _, err := svc.AddEvidenceVersion("e-0001", AddVersionInput{Content: "审批单 v2", Source: "OA"}); err != nil {
		t.Fatalf("追加版本失败: %v", err)
	}

	linked := svc.store.Findings["f-0001"]
	if linked.Status != domain.FindingInReview {
		t.Fatalf("关联结论应进入待复核，实际 %s", linked.Status)
	}
	unlinked := svc.store.Findings[other]
	if unlinked.Status != domain.FindingInReview || unlinked.Revision != 1 {
		t.Fatalf("非关联结论不应被版本更新影响，实际 status=%s revision=%d", unlinked.Status, unlinked.Revision)
	}

	// 旧结论不能自动重新通过：仍有指向旧版本的关系，Stale 为真
	if _, err := svc.ApproveFinding("f-0001"); !errors.Is(err, ErrStaleConclusion) {
		t.Fatalf("期望 ErrStaleConclusion，实际 %v", err)
	}
}

// TestSupportAndRefuteCoexist 支持与反驳同时存在并分别展示。
func TestSupportAndRefuteCoexist(t *testing.T) {
	svc := newTestService()

	refute, err := svc.CreateRelation(RelationInput{
		FindingID: "f-0001", EvidenceID: "e-0001",
		Type: domain.RelationRefute, Note: "另有凭证反驳", Entry: "workpaper",
		ConflictBasis: "工作底稿发现相反流水，依据编号 WB-2026-009",
	})
	if err != nil {
		t.Fatalf("创建反驳关系失败: %v", err)
	}
	support, err := svc.CreateRelation(RelationInput{
		FindingID: "f-0001", EvidenceID: "e-0001",
		Type: domain.RelationSupport, Note: "审批单显示超额", Entry: "canvas",
	})
	if err != nil {
		t.Fatalf("创建支持关系失败: %v", err)
	}
	if refute.ID == support.ID || refute.Type == support.Type {
		t.Fatal("支持与反驳关系必须独立存在")
	}

	// 反驳存在时不能通过结论
	if _, err := svc.ApproveFinding("f-0001"); !errors.Is(err, ErrCannotApprove) {
		t.Fatalf("期望 ErrCannotApprove，实际 %v", err)
	}

	snap := svc.Canvas()
	var supportN, refuteN int
	for _, r := range snap.Relations {
		if r.FindingID == "f-0001" && r.Active {
			switch r.Type {
			case domain.RelationSupport:
				supportN++
			case domain.RelationRefute:
				refuteN++
			}
		}
	}
	if supportN != 1 || refuteN != 1 {
		t.Fatalf("画布应分别展示支持/反驳，实际 support=%d refute=%d", supportN, refuteN)
	}
}

// TestCrossEntryRequiresConflictBasis 不同入口修改关系必须记录冲突依据。
func TestCrossEntryRequiresConflictBasis(t *testing.T) {
	svc := newTestService()

	// r-0001 由 canvas 入口创建，改用 workpaper 入口且不带依据
	_, err := svc.UpdateRelation("r-0001", RelationInput{
		FindingID: "f-0001", EvidenceID: "e-0001",
		Type: domain.RelationRefute, Entry: "workpaper",
	})
	var conflict *ConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("期望 ConflictError，实际 %v", err)
	}

	// 补齐冲突依据后允许修改
	updated, err := svc.UpdateRelation("r-0001", RelationInput{
		FindingID: "f-0001", EvidenceID: "e-0001",
		Type: domain.RelationRefute, Entry: "workpaper",
		ConflictBasis: "工作底稿复核记录 RB-12",
	})
	if err != nil {
		t.Fatalf("带冲突依据的修改应成功: %v", err)
	}
	if updated.ConflictBasis == "" {
		t.Fatal("冲突依据应持久化到关系上")
	}
	last := svc.store.Logs[len(svc.store.Logs)-1]
	if last.ConflictBasis == "" || last.Entry != "workpaper" {
		t.Fatal("变更日志必须记录入口与冲突依据")
	}
}

// TestDeleteEvidenceEntersReview 删除证据进入待复核且关系失效。
func TestDeleteEvidenceEntersReview(t *testing.T) {
	svc := newTestService()

	if err := svc.DeleteEvidence("e-0002"); err != nil {
		t.Fatalf("删除证据失败: %v", err)
	}
	ev := svc.store.Evidence["e-0002"]
	if ev.Status != domain.EvidenceDeleted || ev.DeletedAt == nil {
		t.Fatal("证据应为软删除状态")
	}
	rel := svc.store.Relations["r-0002"]
	if rel.Active || rel.Type != domain.RelationInvalid {
		t.Fatal("删除证据后关系应标记已失效")
	}
	if svc.store.Findings["f-0002"].Status != domain.FindingInReview {
		t.Fatal("已通过结论应因证据删除退回待复核")
	}
	var queued bool
	for _, rv := range svc.store.Reviews {
		if rv.EvidenceID == "e-0002" && !rv.Resolved {
			queued = true
		}
	}
	if !queued {
		t.Fatal("删除证据必须产生待复核项")
	}

	// 恢复证据不会自动复活已失效关系
	if _, err := svc.RestoreEvidence("e-0002"); err != nil {
		t.Fatalf("恢复证据失败: %v", err)
	}
	if rel.Active {
		t.Fatal("恢复证据后旧关系不能自动恢复")
	}
}
