package agg

import (
	"fmt"
	"sort"
	"strings"
)

// 支持的聚合口径。
const (
	MethodCount  = "count"  // 样本计数
	MethodSum    = "sum"    // 求和
	MethodAvg    = "avg"    // 平均值
	MethodMin    = "min"    // 最小值
	MethodMax    = "max"    // 最大值
	MethodUnique = "unique" // 唯一值（负责人去重计数）
)

// 单元格状态：真实值 / 真实零 / 无样本 / 数值全缺失 / 依赖缺口。
const (
	StatusValue   = "value"
	StatusZero    = "zero"
	StatusEmpty   = "empty"
	StatusMissing = "missing"
	StatusGap     = "gap"
)

// QueryConfig 是一次聚合查询的完整口径。服务端保持无状态。
type QueryConfig struct {
	Measure    string     `json:"measure"`
	LeafMethod string     `json:"leafMethod"`
	RowMethod  string     `json:"rowMethod"`
	ColMethod  string     `json:"colMethod"`
	HiddenRows [][]string `json:"hiddenRows"`
	HiddenCols [][]string `json:"hiddenCols"`
	Revision   int64      `json:"revision"`
}

// Cell 是一个分层交叉单元格。Value 为 nil 表示无最终数值。
type Cell struct {
	RowKey    string   `json:"rowKey"`
	ColKey    string   `json:"colKey"`
	RowPath   []string `json:"rowPath"`
	ColPath   []string `json:"colPath"`
	RowDepth  int      `json:"rowDepth"`
	ColDepth  int      `json:"colDepth"`
	Status    string   `json:"status"`
	Value     *float64 `json:"value"`
	Samples   int      `json:"samples"`
	Missing   int      `json:"missing"`
	Unique    int      `json:"unique,omitempty"`
	Method    string   `json:"method"`
	Synthetic bool     `json:"synthetic,omitempty"`
	Note      string   `json:"note,omitempty"`
}

// Gap 描述分层聚合中的依赖缺口，与正常结果分开展示。
type Gap struct {
	Kind      string   `json:"kind"`
	Path      []string `json:"path"`
	Axis      string   `json:"axis"`
	FactCount int      `json:"factCount"`
	Reason    string   `json:"reason"`
}

// Result 是全量或增量聚合结果。
type Result struct {
	Revision int64       `json:"revision"`
	Config   QueryConfig `json:"config"`
	Cells    []Cell      `json:"cells"`
	Gaps     []Gap       `json:"gaps"`
	Partial  bool        `json:"partial"`
}

type group struct {
	path      []string
	depth     int
	hidden    bool
	synthetic bool
}

func keyOf(path []string) string { return strings.Join(path, "/") }

func prefixes(path []string) [][]string {
	out := make([][]string, 0, len(path))
	for i := 1; i <= len(path); i++ {
		p := make([]string, i)
		copy(p, path[:i])
		out = append(out, p)
	}
	return out
}

func hiddenSet(hidden [][]string) map[string]bool {
	m := map[string]bool{}
	for _, h := range hidden {
		m[keyOf(h)] = true
	}
	return m
}

// buildGroups 枚举轴上的全部分层分组（含各级小计），并从事实中
// 补抓轴成员缺失的合成分组（依赖缺口）。
func buildGroups(members []Member, facts []Fact, axis string,
	hidden map[string]bool, maxDepth int) ([]group, []Gap) {
	known := map[string]bool{}
	groups := make([]group, 0, len(members)+1)
	for _, m := range members {
		k := keyOf(m.Path)
		known[k] = true
		groups = append(groups, group{
			path:   append([]string(nil), m.Path...),
			depth:  len(m.Path) - 1,
			hidden: hidden[k],
		})
	}
	gapMap := map[string]int{}
	for _, f := range facts {
		var p []string
		if axis == "row" {
			p = f.RowPath
		} else {
			p = f.ColPath
		}
		for _, pref := range prefixes(p) {
			k := keyOf(pref)
			if !known[k] {
				gapMap[k]++
			}
		}
	}
	gaps := make([]Gap, 0, len(gapMap))
	keys := make([]string, 0, len(gapMap))
	for k := range gapMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		path := strings.Split(k, "/")
		// 仅最深缺口生成合成分组，祖先缺口在缺口面板中列出。
		if len(path) == maxDepth {
			groups = append(groups, group{
				path:      path,
				depth:     len(path) - 1,
				synthetic: true,
			})
		}
		gaps = append(gaps, Gap{
			Kind:      "missingMember",
			Axis:      axis,
			Path:      path,
			FactCount: gapMap[k],
			Reason:    fmt.Sprintf("轴成员缺失：%s 下的事实无法归入任何已声明分组", strings.Join(path, " / ")),
		})
	}
	return groups, gaps
}

func matches(path, prefix []string) bool {
	if len(prefix) > len(path) {
		return false
	}
	for i := range prefix {
		if path[i] != prefix[i] {
			return false
		}
	}
	return true
}
