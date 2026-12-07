package service

import (
	"sort"

	"auditcanvas/internal/domain"
)

// RelationChange 表示一条关系在两个版本间的变化。
type RelationChange struct {
	RelationID string              `json:"relationId"`
	FindingID  string              `json:"findingId"`
	EvidenceID string              `json:"evidenceId"`
	Change     string              `json:"change"` // added | removed | type_changed
	FromType   domain.RelationType `json:"fromType,omitempty"`
	ToType     domain.RelationType `json:"toType,omitempty"`
	ActiveFrom bool                `json:"activeFrom"`
	ActiveTo   bool                `json:"activeTo"`
}

// VersionDiff 两个证据版本的关系对比结果。
type VersionDiff struct {
	EvidenceID   string           `json:"evidenceId"`
	FromVersion  int              `json:"fromVersion"`
	ToVersion    int              `json:"toVersion"`
	Changes      []RelationChange `json:"changes"`
	SupportCount map[int]int      `json:"supportCount"`
	RefuteCount  map[int]int      `json:"refuteCount"`
	PendingCount map[int]int      `json:"pendingCount"`
	InvalidCount map[int]int      `json:"invalidCount"`
}

// DiffVersions 对比某证据两个版本下的关系集合。
// 支持与反驳分别统计；该计算无状态，调用方可在前端保留当前选择。
func (s *Service) DiffVersions(evidenceID string, fromVer, toVer int) (*VersionDiff, error) {
	s.store.RLock()
	defer s.store.RUnlock()

	ev, ok := s.store.Evidence[evidenceID]
	if !ok {
		return nil, ErrNotFound
	}
	if fromVer < 1 || toVer < 1 || fromVer > ev.CurrentVersion || toVer > ev.CurrentVersion {
		return nil, ErrInvalidVersion
	}

	type key struct{ finding, rel string }
	collect := func(ver int) map[key]*domain.Relation {
		out := map[key]*domain.Relation{}
		for _, r := range s.store.Relations {
			if r.EvidenceID != evidenceID || r.EvidenceVer != ver {
				continue
			}
			out[key{r.FindingID, r.ID}] = r
		}
		return out
	}
	fromSet := collect(fromVer)
	toSet := collect(toVer)

	diff := &VersionDiff{
		EvidenceID: evidenceID, FromVersion: fromVer, ToVersion: toVer,
		SupportCount: map[int]int{}, RefuteCount: map[int]int{},
		PendingCount: map[int]int{}, InvalidCount: map[int]int{},
	}

	counts := func(ver int, set map[key]*domain.Relation) {
		for _, r := range set {
			switch r.Type {
			case domain.RelationSupport:
				diff.SupportCount[ver]++
			case domain.RelationRefute:
				diff.RefuteCount[ver]++
			case domain.RelationPending:
				diff.PendingCount[ver]++
			case domain.RelationInvalid:
				diff.InvalidCount[ver]++
			}
		}
	}
	counts(fromVer, fromSet)
	counts(toVer, toSet)

	seen := map[key]bool{}
	for k, old := range fromSet {
		seen[k] = true
		next, ok := toSet[k]
		if !ok {
			diff.Changes = append(diff.Changes, RelationChange{
				RelationID: old.ID, FindingID: old.FindingID, EvidenceID: evidenceID,
				Change: "removed", FromType: old.Type, ActiveFrom: old.Active,
			})
			continue
		}
		if old.Type != next.Type {
			diff.Changes = append(diff.Changes, RelationChange{
				RelationID: old.ID, FindingID: old.FindingID, EvidenceID: evidenceID,
				Change: "type_changed", FromType: old.Type, ToType: next.Type,
				ActiveFrom: old.Active, ActiveTo: next.Active,
			})
		}
	}
	for k, next := range toSet {
		if seen[k] {
			continue
		}
		diff.Changes = append(diff.Changes, RelationChange{
			RelationID: next.ID, FindingID: next.FindingID, EvidenceID: evidenceID,
			Change: "added", ToType: next.Type, ActiveTo: next.Active,
		})
	}
	sort.Slice(diff.Changes, func(i, j int) bool {
		return diff.Changes[i].RelationID < diff.Changes[j].RelationID
	})
	return diff, nil
}
