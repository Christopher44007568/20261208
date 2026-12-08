package a11y

import (
	"fmt"
	"sort"
)

var roleLabels = map[string]string{
	"document":      "文档",
	"main":          "主内容",
	"heading":       "标题",
	"group":         "分组",
	"region":        "区域",
	"complementary": "补充区域",
	"text":          "文本",
	"status":        "状态文本",
	"table":         "表格",
	"row":           "表格行",
	"cell":          "单元格",
	"button":        "按钮",
	"link":          "链接",
	"textbox":       "文本框",
	"radio":         "单选按钮",
}

func roleLabel(role string) string {
	if label, ok := roleLabels[role]; ok {
		return label
	}
	return role
}

func (e *diffEngine) fieldsFor(b, a *flatNode) []FieldChange {
	fields := make([]FieldChange, 0)
	if b.node.Role != a.node.Role {
		fields = append(fields, FieldChange{Field: "role", Before: b.node.Role, After: a.node.Role})
	}
	if b.node.Name != a.node.Name {
		fields = append(fields, FieldChange{Field: "name", Before: b.node.Name, After: a.node.Name})
	}
	if stateString(b.node.States) != stateString(a.node.States) {
		fields = append(fields, FieldChange{Field: "states", Before: stateString(b.node.States), After: stateString(a.node.States)})
	}
	parentBefore, parentAfter := "", ""
	if b.parent != nil {
		parentBefore = b.parent.node.ID
	}
	if a.parent != nil {
		parentAfter = a.parent.node.ID
	}
	if parentBefore != parentAfter {
		fields = append(fields, FieldChange{Field: "parent", Before: b.parentPath, After: a.parentPath})
	}
	return fields
}

func primaryKind(fields []FieldChange) string {
	hasRole, hasName, hasState, hasParent := false, false, false, false
	for _, f := range fields {
		switch f.Field {
		case "role":
			hasRole = true
		case "name":
			hasName = true
		case "states":
			hasState = true
		case "parent":
			hasParent = true
		}
	}
	switch {
	case hasRole && hasName:
		return "role"
	case hasRole:
		return "role"
	case hasName:
		return "name"
	case hasState:
		return "state"
	case hasParent:
		return "parent"
	default:
		return "role"
	}
}

func (e *diffEngine) summaryFor(m *nodeMatch, fields []FieldChange) string {
	if len(fields) == 0 {
		return ""
	}
	if len(fields) > 1 {
		return fmt.Sprintf("%s的 %d 项属性发生变化", roleLabel(m.after.node.Role), len(fields))
	}
	f := fields[0]
	switch f.Field {
	case "role":
		return fmt.Sprintf("角色由 %s 变为 %s", f.Before, f.After)
	case "name":
		return fmt.Sprintf("名称由“%s”变为“%s”", f.Before, f.After)
	case "states":
		return fmt.Sprintf("状态由 %s 变为 %s", f.Before, f.After)
	case "parent":
		return "父级归属发生变化"
	default:
		return "节点属性发生变化"
	}
}

func (e *diffEngine) buildMatchedDiffs() []Diff {
	out := make([]Diff, 0)
	for _, m := range e.matches {
		fields := e.fieldsFor(m.before, m.after)
		if len(fields) == 0 {
			continue
		}
		kind := primaryKind(fields)
		affected := append(subtreeIDs(m.before), subtreeIDs(m.after)...)
		out = append(out, Diff{
			ID:           stableDiffID(m.before, m.after),
			Kind:         kind,
			Summary:      e.summaryFor(m, fields),
			Detail:       "该节点已按角色、名称和父子关系对齐。所有变化均来自只读快照，不会向目标页面发送事件。",
			Alignment:    m.alignment,
			Conflict:     m.ambiguous,
			Status:       "active",
			Before:       diffNode(m.before),
			After:        diffNode(m.after),
			ParentBefore: diffNode(m.before.parent),
			ParentAfter:  diffNode(m.after.parent),
			Fields:       fields,
			AffectedIDs:  affected,
		})
	}
	return out
}

func (e *diffEngine) topUnmatched(side []*flatNode, sideAfter bool) []*flatNode {
	out := make([]*flatNode, 0)
	for _, n := range side {
		if n.parent == nil {
			out = append(out, n)
			continue
		}
		if sideAfter && e.matchedA[n.parent] == nil {
			continue
		}
		if !sideAfter && e.matchedB[n.parent] == nil {
			continue
		}
		out = append(out, n)
	}
	return out
}

func siblingDuplicate(n *flatNode, matched map[*flatNode]*nodeMatch, sideAfter bool) bool {
	if n.parent == nil {
		return false
	}
	children := n.parent.children
	count := 0
	for _, sibling := range children {
		if sibling.node.Role != n.node.Role || sibling.node.Name != n.node.Name {
			continue
		}
		if sibling == n {
			continue
		}
		count++
	}
	if sideAfter {
		return count > 0
	}
	return count > 0
}

func (e *diffEngine) buildUnmatchedDiffs(sideAfter bool) []Diff {
	side := e.unmatchedBefore()
	if sideAfter {
		side = e.unmatchedAfter()
	}
	top := e.topUnmatched(side, sideAfter)
	out := make([]Diff, 0)
	for _, n := range top {
		parent := n.parent
		kind, title := "removed", "删除节点"
		var beforeNode, afterNode *DiffNode
		var parentBefore, parentAfter *DiffNode
		var beforeFlat, afterFlat *flatNode
		affected := subtreeIDs(n)
		if sideAfter {
			kind, title = "added", "新增节点"
			afterNode = diffNode(n)
			afterFlat = n
			if parent != nil {
				parentAfter = diffNode(parent)
			}
		} else {
			beforeNode = diffNode(n)
			beforeFlat = n
			if parent != nil {
				parentBefore = diffNode(parent)
			}
		}
		conflict := siblingDuplicate(n, e.matchedA, sideAfter)
		detail := "该节点只存在于修改前快照。"
		alignment := "未匹配：角色 + 名称 + 父级"
		if sideAfter {
			detail = "该节点只存在于修改后快照。"
		}
		if conflict {
			alignment = "低置信度：同级存在同名节点"
			detail += " 同级存在同名节点，自动对齐结果需要人工确认。"
		}
		summary := fmt.Sprintf("%s %s“%s”", title, roleLabel(n.node.Role), n.node.Name)
		out = append(out, Diff{
			ID:           stableDiffID(beforeFlat, afterFlat),
			Kind:         kind,
			Summary:      summary,
			Detail:       detail,
			Alignment:    alignment,
			Conflict:     conflict,
			Status:       "active",
			Before:       beforeNode,
			After:        afterNode,
			ParentBefore: parentBefore,
			ParentAfter:  parentAfter,
			Fields:       []FieldChange{},
			AffectedIDs:  affected,
		})
	}
	return out
}

func diffSortKey(d Diff, orders map[string]int) int {
	key := 1 << 30
	if d.Before != nil {
		if order, ok := orders["b:"+d.Before.ID]; ok && order < key {
			key = order
		}
	}
	if d.After != nil {
		if order, ok := orders["a:"+d.After.ID]; ok && order < key {
			key = order
		}
	}
	return key
}

func (e *diffEngine) buildDiffs() []Diff {
	diffs := e.buildMatchedDiffs()
	diffs = append(diffs, e.buildUnmatchedDiffs(false)...)
	diffs = append(diffs, e.buildUnmatchedDiffs(true)...)

	orders := map[string]int{}
	for _, n := range e.before {
		orders["b:"+n.node.ID] = n.order
	}
	for _, n := range e.after {
		orders["a:"+n.node.ID] = n.order
	}
	sort.SliceStable(diffs, func(i, j int) bool {
		return diffSortKey(diffs[i], orders) < diffSortKey(diffs[j], orders)
	})
	return diffs
}
