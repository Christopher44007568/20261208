package agg

import "testing"

func defaultCfg() QueryConfig {
	return QueryConfig{
		Measure:    "amount",
		LeafMethod: MethodSum,
		RowMethod:  MethodSum,
		ColMethod:  MethodSum,
		HiddenRows: [][]string{},
		HiddenCols: [][]string{},
	}
}

func findCell(t *testing.T, r *Result, rowKey, colKey string) Cell {
	t.Helper()
	for _, c := range r.Cells {
		if c.RowKey == rowKey && c.ColKey == colKey {
			return c
		}
	}
	t.Fatalf("cell not found: %s x %s", rowKey, colKey)
	return Cell{}
}

func TestZeroDistinctFromEmptyAndMissing(t *testing.T) {
	ds := Generate()
	r := Compute(ds, defaultCfg())

	// 杭州店 x 沙发：两条真实零样本，sum=0 必须标记为 zero。
	zeroCell := findCell(t, r, "华东/杭州店", "家居/沙发")
	if zeroCell.Status != StatusZero || zeroCell.Value == nil || *zeroCell.Value != 0 {
		t.Fatalf("真实零值处理错误: %+v", zeroCell)
	}
	if zeroCell.Samples != 2 {
		t.Fatalf("零值样本计数应为 2，得到 %d", zeroCell.Samples)
	}

	// 天津店 x 电子：完全无样本。
	emptyCell := findCell(t, r, "华北/天津店", "电子")
	if emptyCell.Status != StatusEmpty || emptyCell.Value != nil {
		t.Fatalf("无样本区间处理错误: %+v", emptyCell)
	}

	// 上海店 x 耳机：存在样本但 amount 全缺失。
	missingCell := findCell(t, r, "华东/上海店", "电子/耳机")
	if missingCell.Status != StatusMissing || missingCell.Value != nil {
		t.Fatalf("缺失值处理错误: %+v", missingCell)
	}
	if missingCell.Missing != 1 || missingCell.Samples != 1 {
		t.Fatalf("缺失计数错误: %+v", missingCell)
	}
}

func TestCountMethodTreatsMissingAsSample(t *testing.T) {
	ds := Generate()
	cfg := defaultCfg()
	cfg.LeafMethod = MethodCount
	r := Compute(ds, cfg)
	c := findCell(t, r, "华东/上海店", "电子/耳机")
	if c.Status != StatusValue || c.Value == nil || *c.Value != 1 {
		t.Fatalf("计数口径应把缺失数值计入样本: %+v", c)
	}
}

func TestUniqueMethod(t *testing.T) {
	ds := Generate()
	cfg := defaultCfg()
	cfg.LeafMethod = MethodUnique
	r := Compute(ds, cfg)
	// 上海店 x 手机：负责人 Alice 重复，唯一值应为 2。
	c := findCell(t, r, "华东/上海店", "电子/手机")
	if c.Value == nil || *c.Value != 2 {
		t.Fatalf("唯一值计数错误: %+v", c)
	}
}

func TestSyntheticGapNotAnswer(t *testing.T) {
	ds := Generate()
	r := Compute(ds, defaultCfg())
	var gapCount int
	for _, c := range r.Cells {
		if c.Synthetic {
			gapCount++
			if c.Status != StatusGap || c.Value != nil {
				t.Fatalf("缺口占位单元格不得携带最终数值: %+v", c)
			}
		}
	}
	if gapCount == 0 {
		t.Fatal("应至少存在一个依赖缺口单元格（重庆店/西南）")
	}
	if len(r.Gaps) == 0 {
		t.Fatal("缺口面板数据为空")
	}
}

func TestDeltaOnlyAffectedCells(t *testing.T) {
	ds := Generate()
	prev := defaultCfg()
	cur := defaultCfg()
	cur.LeafMethod = MethodCount
	cur.Revision = 2

	delta := BuildDelta(ds, DeltaRequest{Previous: prev, Current: cur})
	if !delta.Partial {
		t.Fatal("叶子口径变化应返回增量结果")
	}
	maxRow := maxDepth(ds.Rows)
	maxCol := maxDepth(ds.Cols)
	for _, c := range delta.Cells {
		if c.Method != MethodCount {
			t.Fatalf("增量混入了未受影响口径的单元格: %+v", c)
		}
		if c.RowDepth != maxRow || c.ColDepth != maxCol {
			t.Fatalf("叶子口径变化不应重算小计单元格: %+v", c)
		}
	}

	// 仅行小计口径变化：增量只含行小计单元格。
	cur2 := defaultCfg()
	cur2.RowMethod = MethodAvg
	delta2 := BuildDelta(ds, DeltaRequest{Previous: defaultCfg(), Current: cur2})
	for _, c := range delta2.Cells {
		if c.RowDepth >= maxRow {
			t.Fatalf("行小计口径变化不应重算叶子行: %+v", c)
		}
		if c.Method != MethodAvg {
			t.Fatalf("增量单元格口径错误: %+v", c)
		}
	}

	// 口径完全不变时增量必须为空，不触发任何重算。
	empty := BuildDelta(ds, DeltaRequest{Previous: defaultCfg(), Current: defaultCfg()})
	if len(empty.Cells) != 0 {
		t.Fatalf("无口径变化时不应返回补丁单元格，得到 %d", len(empty.Cells))
	}
}

func TestHiddenMembersStillAggregate(t *testing.T) {
	ds := Generate()
	cfg := defaultCfg()
	cfg.HiddenCols = [][]string{{"电子", "手机"}}
	r := Compute(ds, cfg)

	// 隐藏叶子后，华东 x 电子 的小计仍包含手机的事实。
	sub := findCell(t, r, "华东", "电子")
	visibleOnly := findCell(t, r, "华东", "电子/耳机")
	if sub.Samples <= visibleOnly.Samples {
		t.Fatalf("隐藏成员的事实必须继续计入上级聚合: 小计 %d, 可见 %d",
			sub.Samples, visibleOnly.Samples)
	}
	var hiddenGap bool
	for _, g := range r.Gaps {
		if g.Kind == "hiddenContribution" && g.Axis == "col" && g.FactCount > 0 {
			hiddenGap = true
		}
	}
	if !hiddenGap {
		t.Fatal("隐藏成员贡献应作为依赖缺口单列")
	}
}
