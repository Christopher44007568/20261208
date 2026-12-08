package a11y

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type Service struct {
	mu    sync.Mutex
	cases map[string]*caseState
	order []string
}

type caseState struct {
	sample     SampleCase
	after      *Node
	revision   int
	fixedCount int
	history    []HistoryEntry
}

func NewService() *Service {
	s := &Service{cases: map[string]*caseState{}, order: []string{}}
	for _, sample := range sampleCases() {
		state := &caseState{
			sample:   sample,
			after:    cloneTree(sample.After),
			revision: 1,
		}
		s.cases[sample.Meta.BusinessNo] = state
		s.order = append(s.order, sample.Meta.BusinessNo)
	}
	for _, state := range s.cases {
		s.resetState(state, false)
	}
	return s
}

func (s *Service) resetState(state *caseState, addHistory bool) {
	state.after = cloneTree(state.sample.After)
	state.revision = 1
	state.fixedCount = 0
	state.history = nil
	_, summary := calcDiff(state.sample.Before, state.after)
	entry := HistoryEntry{
		ID:            fmt.Sprintf("capture-%s-1", state.sample.Meta.BusinessNo),
		At:            time.Now(),
		Action:        "capture",
		Title:         "载入修改后快照",
		Detail:        "只读抓取完成，开始按角色、名称和父子关系对齐。",
		Revision:      1,
		DiffCount:     summary.Total,
		ConflictCount: summary.Conflict,
	}
	if addHistory {
		entry.Title = "恢复初始测试快照"
		entry.Detail = "样例接口已重置，同一业务编号可重复验证。"
	}
	state.history = []HistoryEntry{entry}
}

func (s *Service) Cases() []CaseOption {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]CaseOption, 0, len(s.order))
	for _, businessNo := range s.order {
		state := s.cases[businessNo]
		meta := state.sample.Meta
		out = append(out, CaseOption{BusinessNo: meta.BusinessNo, CaseName: meta.CaseName, Route: meta.Route})
	}
	return out
}

func (s *Service) Get(businessNo string, reset bool) (DiffResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.cases[businessNo]
	if !ok {
		return DiffResponse{}, errors.New("未找到该业务编号的样例快照")
	}
	if reset {
		s.resetState(state, true)
	}
	return s.response(state), nil
}

func (s *Service) response(state *caseState) DiffResponse {
	diffs, summary := calcDiff(state.sample.Before, state.after)
	summary.Fixed = state.fixedCount
	history := append([]HistoryEntry{}, state.history...)
	return DiffResponse{
		CaseMeta: state.sample.Meta,
		Strategy: "先按角色 + 名称 + 父级逐层对齐；跨父级迁移按完整角色名称匹配；最后以 DOM 锚点和同级位置处理角色/名称同时变化。",
		Summary:  summary,
		Before:   state.sample.Before,
		After:    state.after,
		Diffs:    diffs,
		History:  history,
		Revision: state.revision,
		ReadOnly: true,
	}
}

func (s *Service) Fix(businessNo, diffID string) (DiffResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.cases[businessNo]
	if !ok {
		return DiffResponse{}, errors.New("未找到该业务编号的样例快照")
	}
	diffs, _ := calcDiff(state.sample.Before, state.after)
	var target *Diff
	for i := range diffs {
		if diffs[i].ID == diffID {
			target = &diffs[i]
			break
		}
	}
	if target == nil {
		return DiffResponse{}, errors.New("差异已不存在，可能已被重算")
	}
	if err := applySampleFix(state, target); err != nil {
		return DiffResponse{}, err
	}
	state.revision++
	state.fixedCount++

	entry := HistoryEntry{
		ID:            fmt.Sprintf("fix-%s-%d", businessNo, state.revision),
		At:            time.Now(),
		Action:        "recalculate",
		Title:         "修复一项并重算相关子树",
		Detail:        "样例接口模拟外部页面已完成修复；查看器只读取新快照，没有发送 focus、click 或任何页面动作。",
		Revision:      state.revision,
		DiffCount:     len(diffs),
		ConflictCount: countConflicts(diffs),
		Archived:      cloneDiffs(diffs),
		Recalculated:  recalculatedIDs(target),
	}
	state.history = append([]HistoryEntry{entry}, state.history...)
	return s.response(state), nil
}

func countConflicts(diffs []Diff) int {
	n := 0
	for _, d := range diffs {
		if d.Conflict {
			n++
		}
	}
	return n
}

func cloneDiffs(diffs []Diff) []Diff {
	out := make([]Diff, len(diffs))
	copy(out, diffs)
	return out
}

func recalculatedIDs(d *Diff) []string {
	ids := append([]string{}, d.AffectedIDs...)
	if d.Before != nil && d.Before.ParentID != "" {
		ids = append(ids, d.Before.ParentID)
	}
	if d.After != nil && d.After.ParentID != "" {
		ids = append(ids, d.After.ParentID)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func applySampleFix(state *caseState, target *Diff) error {
	switch target.Kind {
	case "added":
		if target.After == nil {
			return errors.New("差异缺少修改后节点")
		}
		if !removeNode(state.after, target.After.ID) {
			return errors.New("新增节点已被移除，无法修复")
		}
	case "removed":
		if target.Before == nil {
			return errors.New("差异缺少修改前节点")
		}
		beforeFlat := findFlat(state.sample.Before, target.Before.ID)
		if beforeFlat == nil {
			return errors.New("修改前节点不存在")
		}
		parent := state.after
		if beforeFlat.parent != nil {
			parent = findNode(state.after, beforeFlat.parent.node.ID)
			if parent == nil {
				return errors.New("修改后父级不存在，无法插入修复节点")
			}
		}
		parent.Children = append(parent.Children, cloneTree(beforeFlat.node))
	default:
		if target.Before == nil || target.After == nil {
			return errors.New("差异缺少对照节点")
		}
		before := findNode(state.sample.Before, target.Before.ID)
		after := findNode(state.after, target.After.ID)
		if before == nil || after == nil {
			return errors.New("节点已被重算，无法再次应用修复")
		}
		after.Role = before.Role
		after.Name = before.Name
		after.States = append([]string{}, before.States...)
		if target.Before.ParentID != target.After.ParentID {
			beforeFlat := findFlat(state.sample.Before, target.Before.ID)
			if beforeFlat == nil || beforeFlat.parent == nil {
				return nil
			}
			newParent := findNode(state.after, beforeFlat.parent.node.ID)
			if newParent == nil {
				return errors.New("修改后目标父级不存在")
			}
			if !removeNode(state.after, after.ID) {
				return errors.New("无法从原父级移除节点")
			}
			newParent.Children = append(newParent.Children, after)
		}
	}
	return nil
}

func findNode(root *Node, id string) *Node {
	if root == nil {
		return nil
	}
	if root.ID == id {
		return root
	}
	for _, child := range root.Children {
		if found := findNode(child, id); found != nil {
			return found
		}
	}
	return nil
}

func findFlat(root *Node, id string) *flatNode {
	for _, n := range flattenTree(root) {
		if n.node.ID == id {
			return n
		}
	}
	return nil
}

func removeNode(root *Node, id string) bool {
	if root == nil {
		return false
	}
	for i, child := range root.Children {
		if child.ID == id {
			root.Children = append(root.Children[:i], root.Children[i+1:]...)
			return true
		}
		if removeNode(child, id) {
			return true
		}
	}
	return false
}

func BusinessNoFromQuery(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "WO-2026-0801"
	}
	return value
}
