package flow

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrFlowNotFound    = errors.New("flow not found")
	ErrVersionNotFound = errors.New("version not found")
	ErrNodeNotFound    = errors.New("node not found")
	ErrAltNotFound     = errors.New("alternative not found")
	ErrRecordImmutable = errors.New("completed processing records are immutable")
)

// Store 内存存储：流程、版本、库存计算缓存、处理记录
type Store struct {
	mu        sync.RWMutex
	Materials map[string]*Material
	Flows     map[string]*Flow
	Records   []*Record
	Calcs     map[string]*CalcResult // flowID -> 最近一次计算
	seq       int
}

func NewStore() *Store {
	return &Store{
		Materials: map[string]*Material{},
		Flows:     map[string]*Flow{},
		Calcs:     map[string]*CalcResult{},
	}
}

func (s *Store) nextID(prefix string) string {
	s.seq++
	return fmt.Sprintf("%s-%04d", prefix, s.seq)
}

// Substitute 替换可替代料：生成新版本，只重算受影响节点，历史记录保持不变
func (s *Store) Substitute(flowID, nodeID string, altIndex int, source string) (*FlowVersion, *CalcResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.Flows[flowID]
	if !ok {
		return nil, nil, ErrFlowNotFound
	}
	cur := f.Active()
	if cur == nil {
		return nil, nil, ErrVersionNotFound
	}
	idx := -1
	for i := range cur.Nodes {
		if cur.Nodes[i].ID == nodeID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, nil, ErrNodeNotFound
	}
	if altIndex >= len(cur.Nodes[idx].Alternatives) || altIndex < -1 {
		return nil, nil, ErrAltNotFound
	}

	// 复制当前版本节点，应用替换，生成新版本
	nodes := make([]Node, len(cur.Nodes))
	copy(nodes, cur.Nodes)
	nodes[idx].ActiveAlt = altIndex
	nv := &FlowVersion{
		Version:   len(f.Versions) + 1,
		Reason:    "substitute",
		Source:    source,
		Note:      fmt.Sprintf("节点 %s 替换可替代料 (alt=%d)", nodeID, altIndex),
		CreatedAt: time.Now(),
		Nodes:     nodes,
	}
	f.Versions = append(f.Versions, nv)
	f.ActiveVersion = nv.Version

	// 只从被替换的节点开始重算
	calc := Recalculate(f, idx, s.Calcs[flowID])
	s.Calcs[flowID] = calc
	return nv, calc, nil
}

// Rollback 回滚到指定版本：恢复库存计算，不删除任何历史版本与记录
func (s *Store) Rollback(flowID string, version int) (*CalcResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.Flows[flowID]
	if !ok {
		return nil, ErrFlowNotFound
	}
	var target *FlowVersion
	for _, v := range f.Versions {
		if v.Version == version {
			target = v
			break
		}
	}
	if target == nil {
		return nil, ErrVersionNotFound
	}
	// 追加一个回滚版本，保留完整历史
	nodes := make([]Node, len(target.Nodes))
	copy(nodes, target.Nodes)
	nv := &FlowVersion{
		Version:   len(f.Versions) + 1,
		Reason:    "rollback",
		Source:    target.Source,
		Note:      fmt.Sprintf("回滚到版本 %d", version),
		CreatedAt: time.Now(),
		Nodes:     nodes,
	}
	f.Versions = append(f.Versions, nv)
	f.ActiveVersion = nv.Version
	calc := Recalculate(f, 0, nil)
	s.Calcs[flowID] = calc
	return calc, nil
}

// AddRecord 追加一条已完成处理记录（不可变）
func (s *Store) AddRecord(r *Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Immutable = true
	r.Status = "completed"
	s.Records = append(s.Records, r)
}

// DeleteRecord 已完成记录不可删除
func (s *Store) DeleteRecord(id string) error {
	return ErrRecordImmutable
}

// Calc 返回流程当前库存计算（缓存或全量重算）
func (s *Store) Calc(flowID string) (*CalcResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.Flows[flowID]
	if !ok {
		return nil, ErrFlowNotFound
	}
	if c, ok := s.Calcs[flowID]; ok && c.Version == f.ActiveVersion {
		return c, nil
	}
	c := Recalculate(f, 0, nil)
	s.Calcs[flowID] = c
	return c, nil
}
