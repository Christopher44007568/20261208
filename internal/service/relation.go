package service

import (
	"auditcanvas/internal/domain"
)

// RelationInput 创建/修改关系入参。
type RelationInput struct {
	FindingID     string              `json:"findingId"`
	EvidenceID    string              `json:"evidenceId"`
	Type          domain.RelationType `json:"type"`
	Note          string              `json:"note"`
	Entry         string              `json:"entry"`
	ConflictBasis string              `json:"conflictBasis,omitempty"`
}

// CreateRelation 建立发现与证据当前版本的关系。
// 支持与反驳可同时存在；跨入口修改必须携带冲突依据。
func (s *Service) CreateRelation(in RelationInput) (*domain.Relation, error) {
	if !validRelationType(in.Type) {
		return nil, ErrInvalidType
	}
	s.store.Lock()
	defer s.store.Unlock()

	if _, ok := s.store.Findings[in.FindingID]; !ok {
		return nil, ErrNotFound
	}
	ev, ok := s.store.Evidence[in.EvidenceID]
	if !ok {
		return nil, ErrNotFound
	}
	if ev.Status == domain.EvidenceDeleted {
		return nil, ErrDeleted
	}
	entry := orDefaultEntry(in.Entry)

	// 同一发现/证据/版本下同类型关系去重，但支持与反驳允许并存。
	for _, existing := range s.store.Relations {
		if !existing.Active || existing.FindingID != in.FindingID ||
			existing.EvidenceID != in.EvidenceID || existing.Type != in.Type {
			continue
		}
		if existing.SourceEntry != entry && in.ConflictBasis == "" {
			return nil, &ConflictError{Op: "create_relation", Entry: entry}
		}
		return existing, nil
	}

	now := s.store.Now()
	rel := &domain.Relation{
		ID: s.store.NextID("r"), FindingID: in.FindingID, EvidenceID: in.EvidenceID,
		EvidenceVer: ev.CurrentVersion, Type: in.Type, Note: in.Note,
		SourceEntry: entry, ConflictBasis: in.ConflictBasis, Active: true,
		CreatedAt: now, UpdatedAt: now,
	}
	s.store.Relations[rel.ID] = rel
	s.appendLogLocked(domain.ChangeLog{
		RelationID: rel.ID, FindingID: rel.FindingID, EvidenceID: rel.EvidenceID,
		Action: "create", ToType: string(rel.Type), Entry: entry, ConflictBasis: in.ConflictBasis,
	})
	return rel, nil
}

// UpdateRelation 修改关系类型；不同入口修改时需记录冲突依据。
func (s *Service) UpdateRelation(relationID string, in RelationInput) (*domain.Relation, error) {
	if !validRelationType(in.Type) {
		return nil, ErrInvalidType
	}
	s.store.Lock()
	defer s.store.Unlock()

	rel, ok := s.store.Relations[relationID]
	if !ok {
		return nil, ErrNotFound
	}
	entry := orDefaultEntry(in.Entry)
	if rel.SourceEntry != entry && in.ConflictBasis == "" {
		return nil, &ConflictError{Op: "update_relation", Entry: entry}
	}

	from := rel.Type
	now := s.store.Now()
	rel.Type = in.Type
	rel.Note = in.Note
	rel.UpdatedAt = now
	if in.ConflictBasis != "" {
		rel.ConflictBasis = in.ConflictBasis
	}
	s.appendLogLocked(domain.ChangeLog{
		RelationID: rel.ID, FindingID: rel.FindingID, EvidenceID: rel.EvidenceID,
		Action: "update", FromType: string(from), ToType: string(in.Type),
		Entry: entry, ConflictBasis: in.ConflictBasis,
	})
	return rel, nil
}

// RemoveRelation 解除关系（软删除，保留审计轨迹）。
func (s *Service) RemoveRelation(relationID, entry, conflictBasis string) error {
	s.store.Lock()
	defer s.store.Unlock()

	rel, ok := s.store.Relations[relationID]
	if !ok {
		return ErrNotFound
	}
	entry = orDefaultEntry(entry)
	if rel.SourceEntry != entry && conflictBasis == "" {
		return &ConflictError{Op: "remove_relation", Entry: entry}
	}
	rel.Active = false
	rel.Type = domain.RelationInvalid
	rel.UpdatedAt = s.store.Now()
	s.appendLogLocked(domain.ChangeLog{
		RelationID: rel.ID, FindingID: rel.FindingID, EvidenceID: rel.EvidenceID,
		Action: "remove", FromType: string(rel.Type), ToType: string(domain.RelationInvalid),
		Entry: entry, ConflictBasis: conflictBasis,
	})
	return nil
}

func orDefaultEntry(entry string) string {
	if entry == "" {
		return "canvas"
	}
	return entry
}
