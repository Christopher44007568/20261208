package service

import (
	"auditcanvas/internal/domain"
)

// ResolveReview 关闭待复核项。
func (s *Service) ResolveReview(reviewID string) error {
	s.store.Lock()
	defer s.store.Unlock()

	rv, ok := s.store.Reviews[reviewID]
	if !ok {
		return ErrNotFound
	}
	rv.Resolved = true
	return nil
}

// ApproveFinding 人工通过结论。
// 旧结论（Stale）不能自动重新通过；仍存在反驳/待核实关系时也不能通过。
func (s *Service) ApproveFinding(findingID string) (*domain.Finding, error) {
	s.store.Lock()
	defer s.store.Unlock()

	f, ok := s.store.Findings[findingID]
	if !ok {
		return nil, ErrNotFound
	}
	if s.isStaleLocked(findingID) {
		return nil, ErrStaleConclusion
	}

	var hasSupport bool
	for _, r := range s.store.Relations {
		if !r.Active || r.FindingID != findingID {
			continue
		}
		switch r.Type {
		case domain.RelationRefute, domain.RelationPending:
			return nil, ErrCannotApprove
		case domain.RelationSupport:
			hasSupport = true
		}
	}
	if !hasSupport {
		return nil, ErrCannotApprove
	}
	f.Status = domain.FindingPassed
	f.Revision++
	f.UpdatedAt = s.store.Now()
	s.appendLogLocked(domain.ChangeLog{
		FindingID: findingID, Action: "approve", Entry: "review",
	})
	return f, nil
}

// RejectFinding 人工驳回结论。
func (s *Service) RejectFinding(findingID string) (*domain.Finding, error) {
	s.store.Lock()
	defer s.store.Unlock()

	f, ok := s.store.Findings[findingID]
	if !ok {
		return nil, ErrNotFound
	}
	f.Status = domain.FindingRejected
	f.Revision++
	f.UpdatedAt = s.store.Now()
	s.appendLogLocked(domain.ChangeLog{
		FindingID: findingID, Action: "reject", Entry: "review",
	})
	return f, nil
}
