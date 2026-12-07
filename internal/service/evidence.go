package service

import (
	"fmt"

	"auditcanvas/internal/domain"
)

// CreateEvidenceInput 创建证据入参。
type CreateEvidenceInput struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Source  string `json:"source"`
}

// CreateEvidence 建立证据及其 v1 版本。
func (s *Service) CreateEvidence(in CreateEvidenceInput) (*domain.Evidence, error) {
	s.store.Lock()
	defer s.store.Unlock()

	now := s.store.Now()
	id := s.store.NextID("e")
	ev := &domain.Evidence{
		ID: id, Name: in.Name, Status: domain.EvidenceActive, CurrentVersion: 1,
		Versions: []domain.EvidenceVersion{{
			Version: 1, Content: in.Content, Source: in.Source,
			Hash: hashContent(in.Content), CreatedAt: now,
		}},
		CreatedAt: now,
	}
	s.store.Evidence[id] = ev
	return ev, nil
}

// AddVersionInput 证据新版本入参；TestRunID 来自 Go 测试端点回传。
type AddVersionInput struct {
	Content   string `json:"content"`
	Source    string `json:"source"`
	TestRunID string `json:"testRunId,omitempty"`
}

// AddEvidenceVersion 追加不可变版本。
// 仅影响与该证据关联的审计结论：已通过结论退回待复核，且不会自动重新通过。
func (s *Service) AddEvidenceVersion(evidenceID string, in AddVersionInput) (*domain.Evidence, error) {
	s.store.Lock()
	defer s.store.Unlock()

	ev, ok := s.store.Evidence[evidenceID]
	if !ok {
		return nil, ErrNotFound
	}
	if ev.Status == domain.EvidenceDeleted {
		return nil, ErrDeleted
	}
	now := s.store.Now()
	newVer := ev.CurrentVersion + 1
	ev.Versions = append(ev.Versions, domain.EvidenceVersion{
		Version: newVer, Content: in.Content, Source: in.Source,
		Hash: hashContent(in.Content), TestRunID: in.TestRunID, CreatedAt: now,
	})
	ev.CurrentVersion = newVer

	affected := map[string]bool{}
	for _, r := range s.store.Relations {
		if r.EvidenceID != evidenceID || !r.Active {
			continue
		}
		affected[r.FindingID] = true
		s.enqueueReviewLocked("evidence_version_bumped", r, "证据发布新版本 v"+itoa(newVer))
		s.appendLogLocked(domain.ChangeLog{
			RelationID: r.ID, FindingID: r.FindingID, EvidenceID: evidenceID,
			Action: "evidence_version_bumped", Entry: "version", TestRunID: in.TestRunID,
		})
	}
	for findingID := range affected {
		f := s.store.Findings[findingID]
		if f != nil && f.Status == domain.FindingPassed {
			// 旧结论不能自动重新通过：退回待复核，等待人工确认。
			f.Status = domain.FindingInReview
			f.Revision++
			f.UpdatedAt = now
		} else if f != nil {
			f.Revision++
			f.UpdatedAt = now
		}
	}
	return ev, nil
}

// DeleteEvidence 软删除证据：关联关系标记已失效并进入待复核队列。
func (s *Service) DeleteEvidence(evidenceID string) error {
	s.store.Lock()
	defer s.store.Unlock()

	ev, ok := s.store.Evidence[evidenceID]
	if !ok {
		return ErrNotFound
	}
	now := s.store.Now()
	ev.Status = domain.EvidenceDeleted
	ev.DeletedAt = &now

	for _, r := range s.store.Relations {
		if r.EvidenceID != evidenceID || !r.Active {
			continue
		}
		r.Type = domain.RelationInvalid
		r.Active = false
		r.UpdatedAt = now
		s.enqueueReviewLocked("evidence_deleted", r, "证据已删除，关系失效")
		s.appendLogLocked(domain.ChangeLog{
			RelationID: r.ID, FindingID: r.FindingID, EvidenceID: evidenceID,
			Action: "invalidated", ToType: string(domain.RelationInvalid), Entry: "evidence",
		})
		if f := s.store.Findings[r.FindingID]; f != nil && f.Status == domain.FindingPassed {
			f.Status = domain.FindingInReview
			f.Revision++
			f.UpdatedAt = now
		}
	}
	return nil
}

// RestoreEvidence 恢复证据；已失效关系不会自动恢复，需人工重新建立。
func (s *Service) RestoreEvidence(evidenceID string) (*domain.Evidence, error) {
	s.store.Lock()
	defer s.store.Unlock()

	ev, ok := s.store.Evidence[evidenceID]
	if !ok {
		return nil, ErrNotFound
	}
	ev.Status = domain.EvidenceActive
	ev.DeletedAt = nil
	return ev, nil
}

func (s *Service) enqueueReviewLocked(reason string, r *domain.Relation, detail string) {
	id := s.store.NextID("rv")
	s.store.Reviews[id] = &domain.ReviewItem{
		ID: id, Reason: reason + ": " + detail,
		FindingID: r.FindingID, EvidenceID: r.EvidenceID,
		RelationID: r.ID, CreatedAt: s.store.Now(),
	}
}

func (s *Service) appendLogLocked(l domain.ChangeLog) {
	l.ID = s.store.NextID("log")
	l.CreatedAt = s.store.Now()
	s.store.Logs = append(s.store.Logs, l)
}

func itoa(n int) string { return fmt.Sprintf("%d", n) }
