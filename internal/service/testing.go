package service

import (
	"fmt"

	"auditcanvas/internal/domain"
)

// TestResult 是本地联调测试端点回传的结构化结果。
type TestResult struct {
	TestRunID  string         `json:"testRunId"`
	EvidenceID string         `json:"evidenceId"`
	Content    string         `json:"content"`
	Source     string         `json:"source"`
	Tag        string         `json:"tag"` // 版本标记，例如 local-test-20261208
	Relations  []TestRelation `json:"relations"`
}

// TestRelation 回传结果中的关系片段。
type TestRelation struct {
	FindingID string              `json:"findingId"`
	Type      domain.RelationType `json:"type"`
	Note      string              `json:"note"`
}

// IngestTestResult 接收 Go 测试端点回传的带版本标记结果，
// 生成证据新版本并重建该证据的关系集合。
func (s *Service) IngestTestResult(tr TestResult) (*domain.Evidence, []domain.Relation, error) {
	if tr.TestRunID == "" || tr.EvidenceID == "" {
		return nil, nil, fmt.Errorf("testRunId 与 evidenceId 必填")
	}
	s.store.Lock()
	defer s.store.Unlock()

	ev, ok := s.store.Evidence[tr.EvidenceID]
	if !ok {
		return nil, nil, ErrNotFound
	}
	if ev.Status == domain.EvidenceDeleted {
		return nil, nil, ErrDeleted
	}

	now := s.store.Now()
	newVer := ev.CurrentVersion + 1
	ev.Versions = append(ev.Versions, domain.EvidenceVersion{
		Version: newVer, Content: tr.Content, Source: tr.Source,
		Hash: hashContent(tr.Content), TestRunID: tr.TestRunID, CreatedAt: now,
	})
	ev.CurrentVersion = newVer

	affected := map[string]bool{}
	for _, r := range s.store.Relations {
		if r.EvidenceID != tr.EvidenceID || !r.Active {
			continue
		}
		affected[r.FindingID] = true
		s.enqueueReviewLocked("test_result_bumped", r,
			"测试回传 "+tr.TestRunID+" 标记 "+tr.Tag+" 生成 v"+itoa(newVer))
	}

	created := make([]domain.Relation, 0, len(tr.Relations))
	for _, trRel := range tr.Relations {
		if !validRelationType(trRel.Type) {
			return nil, nil, ErrInvalidType
		}
		if _, ok := s.store.Findings[trRel.FindingID]; !ok {
			continue
		}
		rel := &domain.Relation{
			ID: s.store.NextID("r"), FindingID: trRel.FindingID, EvidenceID: tr.EvidenceID,
			EvidenceVer: newVer, Type: trRel.Type, Note: trRel.Note,
			SourceEntry: "test-endpoint", Active: true, CreatedAt: now, UpdatedAt: now,
		}
		s.store.Relations[rel.ID] = rel
		created = append(created, *rel)
		affected[trRel.FindingID] = true
		s.appendLogLocked(domain.ChangeLog{
			RelationID: rel.ID, FindingID: rel.FindingID, EvidenceID: tr.EvidenceID,
			Action: "test_ingest", ToType: string(rel.Type),
			Entry: "test-endpoint", TestRunID: tr.TestRunID,
		})
	}

	for findingID := range affected {
		f := s.store.Findings[findingID]
		if f != nil && f.Status == domain.FindingPassed {
			// 版本更新只影响关联结论：旧结论不自动重新通过。
			f.Status = domain.FindingInReview
		}
		if f != nil {
			f.Revision++
			f.UpdatedAt = now
		}
	}
	return ev, created, nil
}
