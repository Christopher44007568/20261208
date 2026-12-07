package agg

import (
	"sort"
	"strings"
)

type eval struct {
	samples int
	missing int
	sum     float64
	min     float64
	max     float64
	uniq    map[string]bool
}

func newEval() *eval {
	return &eval{uniq: map[string]bool{}}
}

func (e *eval) add(f Fact, measure string) {
	e.samples++
	if measure == "quantity" {
		v := float64(f.Quantity)
		e.sum += v
		if e.samples-e.missing == 1 {
			e.min, e.max = v, v
		} else if v < e.min {
			e.min = v
		} else if v > e.max {
			e.max = v
		}
		return
	}
	if f.Amount == nil {
		e.missing++
		return
	}
	v := *f.Amount
	e.sum += v
	if e.samples-e.missing == 1 {
		e.min, e.max = v, v
	} else if v < e.min {
		e.min = v
	} else if v > e.max {
		e.max = v
	}
	e.uniq[f.Owner] = true
}

func (e *eval) value(method string) (float64, string) {
	switch method {
	case MethodCount:
		return float64(e.samples), StatusValue
	case MethodUnique:
		return float64(len(e.uniq)), StatusValue
	case MethodSum:
		if e.samples-e.missing == 0 {
			if e.samples == 0 {
				return 0, StatusEmpty
			}
			return 0, StatusMissing
		}
		return e.sum, classifyZero(e.sum)
	case MethodAvg:
		n := e.samples - e.missing
		if n == 0 {
			if e.samples == 0 {
				return 0, StatusEmpty
			}
			return 0, StatusMissing
		}
		return e.sum / float64(n), classifyZero(e.sum)
	case MethodMin:
		n := e.samples - e.missing
		if n == 0 {
			if e.samples == 0 {
				return 0, StatusEmpty
			}
			return 0, StatusMissing
		}
		return e.min, classifyZero(e.min)
	case MethodMax:
		n := e.samples - e.missing
		if n == 0 {
			if e.samples == 0 {
				return 0, StatusEmpty
			}
			return 0, StatusMissing
		}
		return e.max, classifyZero(e.max)
	}
	return 0, StatusEmpty
}

func classifyZero(v float64) string {
	if v == 0 {
		return StatusZero
	}
	return StatusValue
}

// scope 标识一次计算覆盖的单元格范围，用于增量更新。
type scope struct {
	method    string
	rowPrefix []string // 空表示整轴
	colPrefix []string
}

func cellMethod(cfg QueryConfig, rowDepth, colDepth, maxRow, maxCol int) string {
	if rowDepth < maxRow && colDepth < maxCol {
		// 行/列同时为小计：沿用行小计口径。
		return cfg.RowMethod
	}
	if rowDepth < maxRow {
		return cfg.RowMethod
	}
	if colDepth < maxCol {
		return cfg.ColMethod
	}
	return cfg.LeafMethod
}

func inScope(c Cell, sc *scope) bool {
	if sc == nil {
		return true
	}
	if !matches(c.RowPath, sc.rowPrefix) {
		return false
	}
	if !matches(c.ColPath, sc.colPrefix) {
		return false
	}
	return c.Method == sc.method
}

// Compute 按口径计算全量结果。筛选只隐藏轴成员，事实仍全部参与底层聚合。
func Compute(ds *DataSet, cfg QueryConfig) *Result {
	return computeScoped(ds, cfg, nil)
}

func computeScoped(ds *DataSet, cfg QueryConfig, sc *scope) *Result {
	hiddenRows := hiddenSet(cfg.HiddenRows)
	hiddenCols := hiddenSet(cfg.HiddenCols)
	maxRow, maxCol := maxDepth(ds.Rows), maxDepth(ds.Cols)
	rowGroups, rowGaps := buildGroups(ds.Rows, ds.Facts, "row", hiddenRows, maxRow)
	colGroups, colGaps := buildGroups(ds.Cols, ds.Facts, "col", hiddenCols, maxCol)

	cells := make([]Cell, 0, len(rowGroups)*len(colGroups))
	for _, rg := range rowGroups {
		for _, cg := range colGroups {
			ev := newEval()
			for _, f := range ds.Facts {
				if matches(f.RowPath, rg.path) && matches(f.ColPath, cg.path) {
					ev.add(f, cfg.Measure)
				}
			}
			method := cellMethod(cfg, rg.depth, cg.depth, maxRow, maxCol)
			v, status := ev.value(method)
			rowPath := append([]string(nil), rg.path...)
			colPath := append([]string(nil), cg.path...)
			cell := Cell{
				RowKey:    keyOf(rowPath),
				ColKey:    keyOf(colPath),
				RowPath:   rowPath,
				ColPath:   colPath,
				RowDepth:  rg.depth,
				ColDepth:  cg.depth,
				Status:    status,
				Samples:   ev.samples,
				Missing:   ev.missing,
				Unique:    len(ev.uniq),
				Method:    method,
				Synthetic: rg.synthetic || cg.synthetic,
			}
			if status != StatusEmpty && status != StatusMissing {
				cell.Value = &v
			}
			if cell.Synthetic {
				cell.Status = StatusGap
				cell.Value = nil
				cell.Note = "依赖缺口：含未声明轴成员的事实，占位单元格不得作为最终答案"
			}
			if sc != nil && !inScope(cell, sc) {
				continue
			}
			cells = append(cells, cell)
		}
	}
	sort.SliceStable(cells, func(i, j int) bool {
		if cells[i].RowKey != cells[j].RowKey {
			return cells[i].RowKey < cells[j].RowKey
		}
		return cells[i].ColKey < cells[j].ColKey
	})
	gaps := append(rowGaps, colGaps...)
	gaps = append(gaps, hiddenGaps(ds, hiddenRows, hiddenCols)...)
	return &Result{
		Revision: cfg.Revision,
		Config:   cfg,
		Cells:    cells,
		Gaps:     gaps,
		Partial:  sc != nil,
	}
}

func maxDepth(members []Member) int {
	max := 0
	for _, m := range members {
		if d := len(m.Path) - 1; d > max {
			max = d
		}
	}
	return max
}

// hiddenGaps 列出被筛选隐藏但仍携带事实的轴成员：隐藏值仍参与底层聚合，
// 但其贡献在可见视图中不可直接核验，作为依赖缺口单列。
func hiddenGaps(ds *DataSet, hiddenRows, hiddenCols map[string]bool) []Gap {
	var gaps []Gap
	countFor := func(path []string, axis string) int {
		n := 0
		for _, f := range ds.Facts {
			p := f.RowPath
			if axis == "col" {
				p = f.ColPath
			}
			if matches(p, path) {
				n++
			}
		}
		return n
	}
	for k := range hiddenRows {
		path := strings.Split(k, "/")
		gaps = append(gaps, Gap{
			Kind:      "hiddenContribution",
			Axis:      "row",
			Path:      path,
			FactCount: countFor(path, "row"),
			Reason:    "该成员已被筛选隐藏，但其事实仍计入上级分组聚合",
		})
	}
	for k := range hiddenCols {
		path := strings.Split(k, "/")
		gaps = append(gaps, Gap{
			Kind:      "hiddenContribution",
			Axis:      "col",
			Path:      path,
			FactCount: countFor(path, "col"),
			Reason:    "该成员已被筛选隐藏，但其事实仍计入上级分组聚合",
		})
	}
	sort.Slice(gaps, func(i, j int) bool {
		return strings.Join(gaps[i].Path, "/") < strings.Join(gaps[j].Path, "/")
	})
	return gaps
}
