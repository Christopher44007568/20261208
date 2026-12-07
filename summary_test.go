package a11ysummary

import (
	"context"
	"strings"
	"testing"
)

func mergeState() SelectionState {
	return SelectionState{
		Version:        "v1",
		CurrentGroupID: "g-north",
		SelectedIDs:    []string{"item-00001", "item-00002", "item-00401", "item-00801"},
		ExcludedIDs:    []string{"item-00002", "item-00402"},
		FocusItemID:    "item-00001",
	}
}

func fetchVersion(t *testing.T, sim *Simulator, version string) *Payload {
	t.Helper()
	p, err := sim.Fetch(context.Background(), version, FetchOptions{})
	if err != nil {
		t.Fatalf("fetch %s: %v", version, err)
	}
	return p
}

// Invariant merge-counts: 有效已选 3（排除优先）、排除 2、当前华北组已选 1，跨 6 组合并。
func TestMergeCounts(t *testing.T) {
	sim := NewSimulator()
	s := MergeSummary(fetchVersion(t, sim, "v1"), mergeState())

	if s.Status != StatusReady {
		t.Fatalf("status = %q, want ready", s.Status)
	}
	if s.SelectedTotal != 3 {
		t.Errorf("selectedTotal = %d, want 3 (exclusion wins over selection)", s.SelectedTotal)
	}
	if s.ExcludedTotal != 2 {
		t.Errorf("excludedTotal = %d, want 2", s.ExcludedTotal)
	}
	if s.CurrentGroup.Label != "华北分组" || s.CurrentGroup.Selected != 1 || s.CurrentGroup.Excluded != 1 {
		t.Errorf("currentGroup = %+v", s.CurrentGroup)
	}
	if len(s.CrossFilterGroups) != 6 {
		t.Fatalf("crossFilterGroups = %d, want 6", len(s.CrossFilterGroups))
	}
	want := "当前分组：华北分组，本组已选 1 项；跨 6 个分组共已选 3 项；排除 2 项（华北分组 / 清单项 00002、华东分组 / 清单项 00402）。"
	if s.Announcement != want {
		t.Errorf("announcement = %q\nwant %q", s.Announcement, want)
	}
}

// Invariant missing-deps-no-default: v2 等待状态且华东标签为空、播报只引用稳定 id。
func TestMissingDependenciesNoDefault(t *testing.T) {
	sim := NewSimulator()
	p := fetchVersion(t, sim, "v2")

	s := MergeSummary(p, mergeState())
	if s.Status != StatusWaitingDependencies {
		t.Fatalf("status = %q, want waiting-dependencies", s.Status)
	}
	var east *GroupSummary
	for i := range s.CrossFilterGroups {
		if s.CrossFilterGroups[i].GroupID == "g-east" {
			east = &s.CrossFilterGroups[i]
		}
	}
	if east == nil || !east.PendingDependencies || east.Label != "" {
		t.Fatalf("g-east summary = %+v, want pending with empty label", east)
	}
	if strings.Contains(s.Announcement, "华东分组") {
		t.Errorf("announcement fabricates a default label: %q", s.Announcement)
	}
	want := "有 1 条分组依赖记录缺失，摘要正在等待补齐，不使用默认名称。当前分组：华北分组，本组已选 1 项；跨 6 个分组共已选 3 项；排除 2 项（华北分组 / 清单项 00002）；依赖记录补齐后将自动更新完整摘要。。"
	if s.Announcement != want {
		t.Errorf("announcement = %q\nwant %q", s.Announcement, want)
	}

	// Current group itself pending: announcement references the stable id.
	st := mergeState()
	st.CurrentGroupID = "g-east"
	s2 := MergeSummary(p, st)
	if !s2.CurrentGroup.PendingDependencies || s2.CurrentGroup.Label != "" {
		t.Fatalf("current group = %+v, want pending with empty label", s2.CurrentGroup)
	}
	if !strings.Contains(s2.Announcement, "当前分组 g-east 的档案记录等待补齐") {
		t.Errorf("announcement should reference stable id g-east: %q", s2.Announcement)
	}
	if strings.Contains(s2.Announcement, "华东分组") {
		t.Errorf("announcement fabricates a default label: %q", s2.Announcement)
	}
}

// Identical semantic states across revisions share a signature, so recycled
// nodes are not re-announced after a refetch.
func TestSignatureStableAcrossRevisions(t *testing.T) {
	sim := NewSimulator()
	s1 := MergeSummary(fetchVersion(t, sim, "v1"), mergeState())
	s3 := MergeSummary(fetchVersion(t, sim, "v3"), mergeState())
	if s1.Signature != s3.Signature {
		t.Errorf("v1 signature %q != v3 signature %q", s1.Signature, s3.Signature)
	}
	if len(s1.Signature) != 24 {
		t.Errorf("signature length = %d, want 24", len(s1.Signature))
	}
}
