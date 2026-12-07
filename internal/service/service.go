package service

import (
	"crypto/sha256"
	"encoding/hex"

	"auditcanvas/internal/domain"
	"auditcanvas/internal/store"
)

// Service 承载审计证据关系画布的全部业务规则。
type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service {
	return &Service{store: st}
}

func hashContent(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:12]
}

func validRelationType(t domain.RelationType) bool {
	switch t {
	case domain.RelationSupport, domain.RelationRefute, domain.RelationPending, domain.RelationInvalid:
		return true
	}
	return false
}

// Snapshot 是画布读取模型，Stale 依据当前证据版本动态计算。
type Snapshot struct {
	Findings  []domain.Finding    `json:"findings"`
	Evidence  []domain.Evidence   `json:"evidence"`
	Relations []domain.Relation   `json:"relations"`
	Reviews   []domain.ReviewItem `json:"reviews"`
	Logs      []domain.ChangeLog  `json:"logs"`
}

// Canvas 返回完整画布快照，并计算结论的 Stale 标记。
func (s *Service) Canvas() Snapshot {
	s.store.RLock()
	defer s.store.RUnlock()

	snap := Snapshot{}
	for _, f := range s.store.Findings {
		cp := *f
		cp.Stale = s.isStaleLocked(f.ID)
		snap.Findings = append(snap.Findings, cp)
	}
	for _, e := range s.store.Evidence {
		snap.Evidence = append(snap.Evidence, *e)
	}
	for _, r := range s.store.Relations {
		snap.Relations = append(snap.Relations, *r)
	}
	for _, rv := range s.store.Reviews {
		snap.Reviews = append(snap.Reviews, *rv)
	}
	snap.Logs = append(snap.Logs, s.store.Logs...)
	return snap
}

// isStaleLocked 判定结论依赖的任一关系是否落后于证据当前版本或已失效。
func (s *Service) isStaleLocked(findingID string) bool {
	for _, r := range s.store.Relations {
		if r.FindingID != findingID {
			continue
		}
		ev := s.store.Evidence[r.EvidenceID]
		if ev == nil {
			continue
		}
		if !r.Active || r.Type == domain.RelationInvalid {
			return true
		}
		if r.EvidenceVer < ev.CurrentVersion || ev.Status == domain.EvidenceDeleted {
			return true
		}
	}
	return false
}
