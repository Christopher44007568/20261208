package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"routeconstraint/internal/graph"
)

// Search 执行带版本化缓存的路线搜索。
// 缓存键只包含搜索上下文，不含关闭集合：关闭集合由 version 兜底，
// 关闭或恢复路线点时整批缓存清空，杜绝陈旧结果。
func (s *Store) Search(req graph.SearchRequest) (graph.SearchResponse, bool, int64) {
	key := cacheKey(req)

	s.mu.Lock()
	defer s.mu.Unlock()

	if entry, ok := s.cache[key]; ok && entry.version == s.version {
		return entry.resp, true, s.version
	}
	resp := s.g.Search(req)
	s.cache[key] = cacheEntry{version: s.version, resp: resp}
	return resp, false, s.version
}

func cacheKey(req graph.SearchRequest) string {
	raw := fmt.Sprintf("%s|%s|k=%d|min=%d|role=%s",
		req.Origin, req.Destination, req.K, req.Minute, req.Role)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:12])
}

// FailureCandidate 是失败分支诊断产生的一条候选记录。
type FailureCandidate struct {
	ID          string              `json:"id"`
	Origin      string              `json:"origin"`
	Destination string              `json:"destination"`
	EdgeID      string              `json:"edgeId"`
	FromID      string              `json:"fromId"`
	ToID        string              `json:"toId"`
	Reason      string              `json:"reason"`
	Detail      string              `json:"detail"`
	GraphHash   string              `json:"graphHash"`
	Filter      graph.FilterRequest `json:"filter"`
	Expected    bool                `json:"expected"`
}

// DiagnoseFailures 枚举在当前约束下被拒绝的边，输出失败分支候选。
func (s *Store) DiagnoseFailures(req graph.SearchRequest) []FailureCandidate {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.failures = map[string]FailureCandidate{}
	hash := s.graphHashLocked()
	var out []FailureCandidate

	for _, edge := range sortedEdges(s.g) {
		tried := map[string]bool{}
		directions := []string{edge.From}
		if edge.Direction == graph.BiDirect {
			directions = append(directions, edge.To)
		}
		for _, from := range directions {
			head, rj := s.g.Check(edge, from, req.FilterRequest)
			if rj == nil || tried[rj.Reason+edge.ID+from] {
				continue
			}
			tried[rj.Reason+edge.ID+from] = true
			c := FailureCandidate{
				ID:          failureID(edge.ID, from, rj.Reason),
				Origin:      req.Origin,
				Destination: req.Destination,
				EdgeID:      edge.ID,
				FromID:      rj.FromID,
				ToID:        head,
				Reason:      rj.Reason,
				Detail:      rj.Detail,
				GraphHash:   hash,
				Filter:      req.FilterRequest,
				Expected:    true,
			}
			s.failures[c.ID] = c
			out = append(out, c)
		}
	}
	return out
}

// VerifyFailure 用当前图状态重新验证一条失败分支候选，
// 无副作用、可重复调用；结果包含当前是否仍被拒绝及原因是否一致。
func (s *Store) VerifyFailure(id string) (FailureVerify, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cand, ok := s.failures[id]
	if !ok {
		return FailureVerify{}, false
	}
	edge := s.g.Edges[cand.EdgeID]
	if edge == nil {
		return FailureVerify{Candidate: cand, StillFailing: false,
			CurrentReason: "missing", Recheckable: false}, true
	}
	_, rj := s.g.Check(edge, cand.FromID, cand.Filter)
	result := FailureVerify{Candidate: cand, Recheckable: true, GraphHash: s.graphHashLocked()}
	if rj == nil {
		result.StillFailing = false
		result.CurrentReason = ""
	} else {
		result.StillFailing = true
		result.CurrentReason = rj.Reason
		result.Detail = rj.Detail
	}
	result.ReasonMatches = result.CurrentReason == cand.Reason
	result.HashMatches = result.GraphHash == cand.GraphHash
	return result, true
}

// FailureVerify 是失败分支候选的重复验证结果。
type FailureVerify struct {
	Candidate     FailureCandidate `json:"candidate"`
	StillFailing  bool             `json:"stillFailing"`
	CurrentReason string           `json:"currentReason,omitempty"`
	Detail        string           `json:"detail,omitempty"`
	ReasonMatches bool             `json:"reasonMatches"`
	HashMatches   bool             `json:"hashMatches"`
	Recheckable   bool             `json:"recheckable"`
	GraphHash     string           `json:"graphHash"`
}

func failureID(edgeID, from, reason string) string {
	sum := sha256.Sum256([]byte(edgeID + "|" + from + "|" + reason))
	return "f_" + hex.EncodeToString(sum[:8])
}
