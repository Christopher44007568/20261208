package agg

// DeltaRequest 是增量聚合请求：Previous 为变化前口径，Current 为变化后口径。
type DeltaRequest struct {
	Previous QueryConfig `json:"previous"`
	Current  QueryConfig `json:"current"`
}

func samePaths(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, p := range a {
		seen[keyOf(p)]++
	}
	for _, p := range b {
		seen[keyOf(p)]--
	}
	for _, v := range seen {
		if v != 0 {
			return false
		}
	}
	return true
}

// BuildDelta 根据口径变化推导受影响范围，并只重算这些行列上的单元格。
// 筛选与指标变化影响整张表，需要全量重算（但前端仍保留选择与视口）。
func BuildDelta(ds *DataSet, req DeltaRequest) *Result {
	prev, cur := req.Previous, req.Current
	filterChanged := !samePaths(prev.HiddenRows, cur.HiddenRows) ||
		!samePaths(prev.HiddenCols, cur.HiddenCols) || prev.Measure != cur.Measure
	if filterChanged {
		r := Compute(ds, cur)
		r.Partial = false
		return r
	}
	scopes := []*scope{}
	if cur.LeafMethod != prev.LeafMethod {
		scopes = append(scopes, &scope{method: cur.LeafMethod})
	}
	if cur.RowMethod != prev.RowMethod {
		scopes = append(scopes, &scope{method: cur.RowMethod})
	}
	if cur.ColMethod != prev.ColMethod {
		scopes = append(scopes, &scope{method: cur.ColMethod})
	}
	if len(scopes) == 0 {
		return &Result{
			Revision: cur.Revision,
			Config:   cur,
			Cells:    []Cell{},
			Gaps:     []Gap{},
			Partial:  true,
		}
	}
	merged := computeScoped(ds, cur, scopes[0])
	for _, sc := range scopes[1:] {
		extra := computeScoped(ds, cur, sc)
		merged.Cells = append(merged.Cells, extra.Cells...)
		merged.Gaps = extra.Gaps
	}
	merged.Partial = true
	merged.Revision = cur.Revision
	return merged
}
