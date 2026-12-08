package dqrulebench

import "strings"

// CanonicalRules is the fixed rule catalog used by the boundary suite and
// the demo scenarios.
func CanonicalRules() []Rule {
	return []Rule{
		{
			ID: "r_age_range", Name: "年龄闭区间校验", Enabled: true,
			Operator: OpRange, Field: "age",
			Params:      map[string]any{"min": 0, "max": 120},
			Description: "out_of_range 闭区间 [0,120]，越界命中",
		},
		{
			ID: "r_phone_bad", Name: "手机号格式违规", Enabled: true,
			Operator: OpRegexMismatch, Field: "phone",
			Params:      map[string]any{"pattern": `^1[3-9]\d{9}$`},
			Description: "11 位手机号且第二位 3-9，不匹配即命中",
		},
		{
			ID: "r_name_empty", Name: "姓名为空", Enabled: true,
			Operator: OpEmpty, Field: "name",
			Description: "TrimSpace 后为空或字段缺失即命中",
		},
		{
			ID: "r_name_too_long", Name: "姓名超长", Enabled: true,
			Operator: OpLenGt, Field: "name",
			Params:      map[string]any{"threshold": 50},
			Description: "按 rune 计数，长度 > 50 命中",
		},
		{
			ID: "r_email_bad", Name: "邮箱格式违规", Enabled: true,
			Operator: OpRegexMismatch, Field: "email",
			Params:      map[string]any{"pattern": `^[\w.+-]+@[\w-]+(\.[\w-]+)+$`},
			Description: "缺少域名后缀等非法邮箱命中",
		},
		{
			ID: "r_status_blocked", Name: "黑名单状态精确命中", Enabled: true,
			Operator: OpEq, Field: "status",
			Params:      map[string]any{"value": "blocked"},
			Description: "status == blocked 命中",
		},
		{
			ID: "r_phone_escalate", Name: "手机号违规升级联动", Enabled: true,
			Operator:    OpDependency,
			DependsOn:   []string{"r_phone_bad"},
			Description: "上游 r_phone_bad 命中时联动命中",
		},
	}
}

type boundaryDef struct {
	ID          string
	Group       string
	Name        string
	Description string
	RuleID      string
	Fields      map[string]any
	ExpectHit   bool
	ExpectError bool
}

// BoundaryDefs returns the 18 fixed boundary cases covering numeric, type,
// regex, empty, length, enum and dependency boundaries.
func BoundaryDefs() []boundaryDef {
	return []boundaryDef{
		{ID: "bc-age-0", Group: "numeric-boundary", Name: "年龄下界 0 合法", Description: "out_of_range 闭区间下边界", RuleID: "r_age_range", Fields: map[string]any{"age": 0}},
		{ID: "bc-age-120", Group: "numeric-boundary", Name: "年龄上界 120 合法", Description: "闭区间上边界", RuleID: "r_age_range", Fields: map[string]any{"age": 120}},
		{ID: "bc-age-121", Group: "numeric-boundary", Name: "年龄 121 越界命中", Description: "上界 +1", RuleID: "r_age_range", Fields: map[string]any{"age": 121}, ExpectHit: true},
		{ID: "bc-age-neg1", Group: "numeric-boundary", Name: "年龄 -1 越界命中", Description: "下界 -1", RuleID: "r_age_range", Fields: map[string]any{"age": -1}, ExpectHit: true},
		{ID: "bc-age-text", Group: "type-boundary", Name: "年龄为非数值给出求值错误状态", Description: "类型不匹配不 panic", RuleID: "r_age_range", Fields: map[string]any{"age": "unknown"}, ExpectError: true},
		{ID: "bc-phone-valid", Group: "regex-boundary", Name: "标准手机号不命中格式违规", Description: "11 位且第二位 3-9", RuleID: "r_phone_bad", Fields: map[string]any{"phone": "13800138000"}},
		{ID: "bc-phone-10digits", Group: "regex-boundary", Name: "10 位手机号命中违规", Description: "长度边界少一位", RuleID: "r_phone_bad", Fields: map[string]any{"phone": "1380013800"}, ExpectHit: true},
		{ID: "bc-phone-bad2", Group: "regex-boundary", Name: "第二位为 2 命中违规", Description: "号段边界", RuleID: "r_phone_bad", Fields: map[string]any{"phone": "23800138000"}, ExpectHit: true},
		{ID: "bc-phone-empty", Group: "empty-boundary", Name: "空手机号跳过格式校验", Description: "空值交给必填类规则", RuleID: "r_phone_bad", Fields: map[string]any{"phone": ""}},
		{ID: "bc-name-blank", Group: "empty-boundary", Name: "纯空白姓名判空命中", Description: "TrimSpace 后为空", RuleID: "r_name_empty", Fields: map[string]any{"name": "   \t"}, ExpectHit: true},
		{ID: "bc-name-missing", Group: "empty-boundary", Name: "缺失姓名字段命中", Description: "字段不存在", RuleID: "r_name_empty", Fields: map[string]any{}, ExpectHit: true},
		{ID: "bc-name-50", Group: "length-boundary", Name: "姓名 50 字符不超长", Description: "len_gt 阈值边界", RuleID: "r_name_too_long", Fields: map[string]any{"name": strings.Repeat("名", 50)}},
		{ID: "bc-name-51", Group: "length-boundary", Name: "姓名 51 字符超长命中", Description: "阈值 +1（按 rune 计数）", RuleID: "r_name_too_long", Fields: map[string]any{"name": strings.Repeat("长", 51)}, ExpectHit: true},
		{ID: "bc-email-ok", Group: "regex-boundary", Name: "标准邮箱不命中", Description: "字母数字+域名", RuleID: "r_email_bad", Fields: map[string]any{"email": "a.b+tag@sub.example.com"}},
		{ID: "bc-email-bad", Group: "regex-boundary", Name: "缺少域名后缀命中", Description: "zhaolei@bad", RuleID: "r_email_bad", Fields: map[string]any{"email": "zhaolei@bad"}, ExpectHit: true},
		{ID: "bc-status-blocked", Group: "enum-boundary", Name: "黑名单状态精确命中", Description: "eq 枚举边界", RuleID: "r_status_blocked", Fields: map[string]any{"status": "blocked"}, ExpectHit: true},
		{ID: "bc-status-active", Group: "enum-boundary", Name: "正常状态不命中", Description: "eq 反例", RuleID: "r_status_blocked", Fields: map[string]any{"status": "active"}},
		{ID: "bc-upstream-chain", Group: "dependency-boundary", Name: "上游手机号违规时升级规则联动命中", Description: "依赖链上游命中时 derived 规则命中", RuleID: "r_phone_escalate", Fields: map[string]any{"phone": "12345"}, ExpectHit: true},
	}
}

// RunBoundaryCases executes every boundary definition through the real engine
// and returns records with explicit status and ok flags.
func RunBoundaryCases() []BoundaryCase {
	store, err := OpenStore("")
	if err != nil {
		panic(err)
	}
	bench := NewBench(store)
	for _, rule := range CanonicalRules() {
		if _, err := store.CreateRule(rule); err != nil {
			panic(err)
		}
	}
	defs := BoundaryDefs()
	for _, d := range defs {
		sm := Sample{
			ID:     d.ID,
			Name:   d.Name,
			Object: DataObject{ID: "bc", Fields: d.Fields},
			Expected: map[string]bool{
				d.RuleID: d.ExpectHit,
			},
		}
		if d.ExpectError {
			sm.ExpectedError = map[string]bool{d.RuleID: true}
		}
		if _, err := store.AddSample(sm); err != nil {
			panic(err)
		}
	}
	result, err := bench.Rehearse(RehearseRequest{})
	if err != nil {
		panic(err)
	}
	cells := make(map[string]Cell, len(result.Cells))
	for _, c := range result.Cells {
		cells[cellKey(c.RuleID, c.SampleID)] = c
	}

	cases := make([]BoundaryCase, 0, len(defs))
	for _, d := range defs {
		cell := cells[cellKey(d.RuleID, d.ID)]
		bc := BoundaryCase{
			ID: d.ID, Group: d.Group, Name: d.Name, Description: d.Description,
			RuleID: d.RuleID, Object: DataObject{ID: "bc", Fields: d.Fields},
			ExpectHit: d.ExpectHit, ActualHit: cell.Hit, Detail: cell.Detail,
		}
		if d.ExpectError {
			bc.ExpectError = true
			bc.ActualError = cell.Error
			bc.Status = "error"
			bc.OK = cell.Status == CellError && cell.Error != "" && cell.Hit == d.ExpectHit
		} else {
			bc.Status = "matched"
			bc.OK = cell.Status != CellError && cell.Hit == d.ExpectHit
		}
		cases = append(cases, bc)
	}
	return cases
}
