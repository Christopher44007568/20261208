package store

import (
	"sort"
	"time"

	"routeconstraint/internal/graph"
)

// Draft 是某个对象在交互式路线约束器中的编辑草稿。
// 关闭/折叠是全局路网状态，草稿只保存对象私有的搜索上下文与选择，
// 因此并发编辑多个对象时，重入只会恢复对应对象自己的草稿。
type Draft struct {
	ObjectID  string              `json:"objectId"`
	Search    graph.SearchRequest `json:"search"`
	Selected  int                 `json:"selected"`
	Note      string              `json:"note"`
	UpdatedAt time.Time           `json:"updatedAt"`
}

// SaveDraft 按对象 ID 覆盖保存草稿，对象之间完全隔离。
func (s *Store) SaveDraft(d Draft) Draft {
	s.mu.Lock()
	defer s.mu.Unlock()
	d.ObjectID = normalizeObject(d.ObjectID)
	d.UpdatedAt = time.Now().UTC()
	s.drafts[d.ObjectID] = d
	return d
}

// GetDraft 只读取指定对象的草稿；不存在时返回零值与 false。
func (s *Store) GetDraft(objectID string) (Draft, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.drafts[normalizeObject(objectID)]
	return d, ok
}

// ListDrafts 列出全部对象草稿（有序），用于证明对象间互不串草稿。
func (s *Store) ListDrafts() []Draft {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Draft, 0, len(s.drafts))
	for _, d := range s.drafts {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ObjectID < out[j].ObjectID })
	return out
}

func normalizeObject(id string) string {
	if id == "" {
		return "default"
	}
	return id
}
