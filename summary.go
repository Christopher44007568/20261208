package a11ysummary

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

// Summary status values.
const (
	StatusReady               = "ready"
	StatusWaitingDependencies = "waiting-dependencies"
)

// SelectionState is the full client-side selection model. It is independent
// of virtualization: even though only visible nodes are rendered, the state
// always carries the complete selected / excluded sets plus the focus record.
type SelectionState struct {
	Version        string   `json:"version"`
	CurrentGroupID string   `json:"currentGroupId"`
	SelectedIDs    []string `json:"selectedIds"`
	ExcludedIDs    []string `json:"excludedIds"`
	FocusItemID    string   `json:"focusItemId"`
}

// GroupSummary merges one group's counts into the accessible summary.
type GroupSummary struct {
	GroupID             string `json:"groupId"`
	Label               string `json:"label"`
	Order               int    `json:"order"`
	Total               int    `json:"total"`
	Selected            int    `json:"selected"`
	Excluded            int    `json:"excluded"`
	PendingDependencies bool   `json:"pendingDependencies"`
}

// ExcludedItem describes one excluded row for the summary announcement.
type ExcludedItem struct {
	ID                  string `json:"id"`
	Label               string `json:"label"`
	GroupID             string `json:"groupId"`
	PendingDependencies bool   `json:"pendingDependencies"`
}

// Summary is the merged accessible summary over the complete selection and
// exclusion sets.
type Summary struct {
	Status              string              `json:"status"`
	Signature           string              `json:"signature"`
	Version             string              `json:"version"`
	CurrentGroup        GroupSummary        `json:"currentGroup"`
	SelectedTotal       int                 `json:"selectedTotal"`
	ExcludedTotal       int                 `json:"excludedTotal"`
	CrossFilterGroups   []GroupSummary      `json:"crossFilterGroups"`
	ExcludedItems       []ExcludedItem      `json:"excludedItems"`
	MissingDependencies []MissingDependency `json:"missingDependencies,omitempty"`
	Announcement        string              `json:"announcement"`
}

// MergeSummary combines a simulator payload with the full selection state.
// Exclusions take precedence over selections. Missing dependency records
// yield a waiting summary that references stable ids only — never fabricated
// default labels.
func MergeSummary(p *Payload, st SelectionState) *Summary {
	excluded := make(map[string]bool, len(st.ExcludedIDs))
	for _, id := range st.ExcludedIDs {
		excluded[id] = true
	}
	selected := make(map[string]bool, len(st.SelectedIDs))
	for _, id := range st.SelectedIDs {
		if !excluded[id] {
			selected[id] = true
		}
	}

	missing := make(map[string]bool, len(p.MissingDependencies))
	for _, md := range p.MissingDependencies {
		missing[md.OwnerID] = true
	}
	profiles := make(map[string]Group, len(p.Groups))
	for _, g := range p.Groups {
		profiles[g.ID] = g
	}

	// Aggregate over the complete item set, independent of which nodes are
	// currently rendered by the virtual scroller.
	type agg struct {
		total, selected, excluded int
	}
	byGroup := make(map[string]*agg)
	itemByID := make(map[string]Item, len(p.Items))
	for _, it := range p.Items {
		itemByID[it.ID] = it
		a := byGroup[it.GroupID]
		if a == nil {
			a = &agg{}
			byGroup[it.GroupID] = a
		}
		a.total++
		if selected[it.ID] {
			a.selected++
		}
		if excluded[it.ID] {
			a.excluded++
		}
	}

	groupSummary := func(groupID string) GroupSummary {
		gs := GroupSummary{GroupID: groupID}
		if g, ok := profiles[groupID]; ok && !missing[groupID] {
			gs.Label = g.Label
			gs.Order = g.Order
		} else {
			// Dependency record missing: wait for refill, keep the label
			// empty instead of fabricating a default name.
			gs.PendingDependencies = true
		}
		if a := byGroup[groupID]; a != nil {
			gs.Total = a.total
			gs.Selected = a.selected
			gs.Excluded = a.excluded
		}
		return gs
	}

	s := &Summary{Version: p.Version, ExcludedItems: []ExcludedItem{}}
	s.CurrentGroup = groupSummary(st.CurrentGroupID)
	s.SelectedTotal = len(selected)
	s.ExcludedTotal = len(st.ExcludedIDs)

	for _, seed := range groupSeeds {
		s.CrossFilterGroups = append(s.CrossFilterGroups, groupSummary(seed.id))
	}
	sort.SliceStable(s.CrossFilterGroups, func(i, j int) bool {
		return s.CrossFilterGroups[i].Order < s.CrossFilterGroups[j].Order
	})

	for _, id := range st.ExcludedIDs {
		it := itemByID[id]
		ei := ExcludedItem{ID: id, GroupID: it.GroupID}
		if missing[it.GroupID] {
			ei.PendingDependencies = true
		} else if g, ok := profiles[it.GroupID]; ok {
			ei.Label = g.Label + " / " + it.Label
		}
		s.ExcludedItems = append(s.ExcludedItems, ei)
	}

	s.MissingDependencies = append(s.MissingDependencies, p.MissingDependencies...)
	if len(s.MissingDependencies) > 0 {
		s.Status = StatusWaitingDependencies
	} else {
		s.Status = StatusReady
	}
	s.Announcement = buildAnnouncement(s)
	s.Signature = signSummary(s)
	return s
}

// exclusionPhrase renders the exclusion clause. Pending items contribute to
// the count but their labels are omitted until dependencies are refilled.
func exclusionPhrase(s *Summary) string {
	if s.ExcludedTotal == 0 {
		return "无排除项"
	}
	labels := make([]string, 0, len(s.ExcludedItems))
	for _, ei := range s.ExcludedItems {
		if ei.PendingDependencies || ei.Label == "" {
			continue
		}
		labels = append(labels, ei.Label)
	}
	if len(labels) == 0 {
		return fmt.Sprintf("排除 %d 项", s.ExcludedTotal)
	}
	return fmt.Sprintf("排除 %d 项（%s）", s.ExcludedTotal, strings.Join(labels, "、"))
}

func buildAnnouncement(s *Summary) string {
	cross := fmt.Sprintf("跨 %d 个分组共已选 %d 项", len(s.CrossFilterGroups), s.SelectedTotal)
	if s.Status == StatusWaitingDependencies {
		var current string
		if s.CurrentGroup.PendingDependencies {
			current = fmt.Sprintf("当前分组 %s 的档案记录等待补齐", s.CurrentGroup.GroupID)
		} else {
			current = fmt.Sprintf("当前分组：%s，本组已选 %d 项", s.CurrentGroup.Label, s.CurrentGroup.Selected)
		}
		return fmt.Sprintf("有 %d 条分组依赖记录缺失，摘要正在等待补齐，不使用默认名称。%s；%s；%s；依赖记录补齐后将自动更新完整摘要。。",
			len(s.MissingDependencies), current, cross, exclusionPhrase(s))
	}
	return fmt.Sprintf("当前分组：%s，本组已选 %d 项；%s；%s。",
		s.CurrentGroup.Label, s.CurrentGroup.Selected, cross, exclusionPhrase(s))
}

// signSummary produces a stable signature over the semantic content of the
// summary (excluding version and timestamps), so identical states across
// revisions share a signature and recycled nodes are not re-announced.
func signSummary(s *Summary) string {
	var b strings.Builder
	b.WriteString(s.Status)
	b.WriteString("|")
	b.WriteString(s.Announcement)
	for _, g := range s.CrossFilterGroups {
		fmt.Fprintf(&b, "|%s:%s:%d:%d:%d:%d:%t", g.GroupID, g.Label, g.Order, g.Total, g.Selected, g.Excluded, g.PendingDependencies)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:12])
}
