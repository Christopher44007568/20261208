package snapcmp

import "testing"

func TestDiffFixturePairCoversAllCategories(t *testing.T) {
	base, head := FixturePair()
	result := DiffRecords(base, head)
	byPath := map[string]Change{}
	for _, c := range result.Changes {
		byPath[c.Path] = c
	}

	for _, path := range []string{
		"route.hash", "route.query",
		"filters.status",
		"expanded",
		"formDraft.quantity", "formDraft.priority", "formDraft.note",
		"scroll.worklist",
	} {
		if _, ok := byPath[path]; !ok {
			t.Errorf("固定响应对的差异应包含字段 %s", path)
		}
	}

	exp := byPath["expanded"]
	if len(exp.Added) != 1 || exp.Added[0] != "ORD-1003" {
		t.Errorf("展开项新增应为 [ORD-1003]，实际 %v", exp.Added)
	}
	if len(exp.Removed) != 1 || exp.Removed[0] != "ORD-1001" {
		t.Errorf("展开项移除应为 [ORD-1001]，实际 %v", exp.Removed)
	}
	if byPath["filters.status"].Old != "pending" || byPath["filters.status"].New != "shipped" {
		t.Errorf("状态筛选差异值不正确: %+v", byPath["filters.status"])
	}
	if result.ChangeCount != len(result.Changes) || result.ChangeCount == 0 {
		t.Fatalf("ChangeCount 应与 Changes 长度一致且非零: %+v", result)
	}
}

func TestDiffIdenticalStatesHasNoChanges(t *testing.T) {
	state := DefaultState()
	state.Filters.Keyword = "相同"
	state.Expanded = []string{"A", "B"}
	changes := DiffStates(state, state, nil, nil)
	if len(changes) != 0 {
		t.Fatalf("相同状态不应有差异，实际 %+v", changes)
	}
}

func TestDiffCorruptAnnotation(t *testing.T) {
	base := DefaultState()
	head := DefaultState()
	base.Filters.Status = "pending"
	head.Filters.Status = "shipped"
	changes := DiffStates(base, head, map[string]bool{"filters.status": true}, nil)
	if len(changes) != 1 || changes[0].CorruptIn != "A" {
		t.Fatalf("损坏侧标注应为 A，实际 %+v", changes)
	}
}

func TestDiffExpandedReorderIsSetComparison(t *testing.T) {
	base := DefaultState()
	head := DefaultState()
	base.Expanded = []string{"ORD-1", "ORD-2"}
	head.Expanded = []string{"ORD-2", "ORD-1"}
	changes := DiffStates(base, head, nil, nil)
	if len(changes) != 0 {
		t.Fatalf("仅顺序变化不应判为展开项差异: %+v", changes)
	}
}
