package store

import (
	"sort"
	"sync"

	"routeconstraint/internal/graph"
)

// Store 保存图状态、版本化搜索缓存、失败分支候选与按对象隔离的草稿。
type Store struct {
	mu sync.RWMutex
	g  *graph.Graph

	// version 随关闭/恢复递增，作为搜索缓存失效的版本号。
	version int64
	cache   map[string]cacheEntry

	// drafts 按对象 ID 隔离，重入时只恢复对应对象的草稿。
	drafts map[string]Draft

	// failures 保存最近一次失败分支诊断的候选，供重复验证。
	failures map[string]FailureCandidate
}

type cacheEntry struct {
	version int64
	resp    graph.SearchResponse
}

// New 创建服务状态。
func New(g *graph.Graph) *Store {
	return &Store{
		g:        g,
		cache:    map[string]cacheEntry{},
		drafts:   map[string]Draft{},
		failures: map[string]FailureCandidate{},
	}
}

// Graph 返回内部图指针；调用方必须在 Store 锁内使用。
func (s *Store) Graph() *graph.Graph { return s.g }

// Version 返回当前图版本号。
func (s *Store) Version() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.version
}

// CloseWaypoint 关闭一个路线点并使旧搜索缓存全部失效，
// 之后所有受影响路线的重算都不会命中陈旧缓存。
func (s *Store) CloseWaypoint(nodeID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.g.Nodes[nodeID]
	if n == nil || n.Closed {
		return false
	}
	n.Closed = true
	s.bumpVersionLocked()
	return true
}

// RestoreWaypoint 恢复一个路线点，旧缓存同样失效，
// 避免恢复后返回关闭期间计算出的路径。
func (s *Store) RestoreWaypoint(nodeID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.g.Nodes[nodeID]
	if n == nil || !n.Closed {
		return false
	}
	n.Closed = false
	s.bumpVersionLocked()
	return true
}

// SetFolded 仅切换视图折叠状态。折叠不参与路径语义，
// 因此不递增版本、不清空缓存。
func (s *Store) SetFolded(nodeID string, folded bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.g.Nodes[nodeID]
	if n == nil {
		return false
	}
	n.Folded = folded
	return true
}

func (s *Store) bumpVersionLocked() {
	s.version++
	s.cache = map[string]cacheEntry{}
}

// ClosedIDs 返回当前关闭的路线点（有序，便于生成稳定指纹）。
func (s *Store) ClosedIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var ids []string
	for id, n := range s.g.Nodes {
		if n.Closed {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
