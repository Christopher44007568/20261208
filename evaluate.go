package dqrulebench

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// EvalResult is the pure outcome of evaluating one rule against one object.
type EvalResult struct {
	Hit    bool
	Status string // CellEvaluated | CellError | CellSkipped
	Detail string
	Error  string
}

// evalRule evaluates a single rule against an object. upstream maps
// ruleID -> cell result for the same object in the current batch/cache and is
// only used by dependency rules.
func evalRule(rule Rule, obj DataObject, upstream map[string]Cell) EvalResult {
	switch rule.Operator {
	case OpRange:
		return evalRange(rule, obj)
	case OpRegexMismatch:
		return evalRegexMismatch(rule, obj)
	case OpEmpty:
		return evalEmpty(rule, obj)
	case OpLenGt:
		return evalLenGt(rule, obj)
	case OpEq:
		return evalEq(rule, obj)
	case OpDependency:
		return evalDependency(rule, obj, upstream)
	default:
		return EvalResult{Status: CellError, Error: fmt.Sprintf("未知规则算子 %q", rule.Operator), Detail: "unsupported operator"}
	}
}

func fieldValue(obj DataObject, field string) (any, bool) {
	if obj.Fields == nil {
		return nil, false
	}
	v, ok := obj.Fields[field]
	return v, ok
}

// toFloat coerces JSON-decoded and Go-native numeric values.
func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case jsonNumber:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

type jsonNumber interface{ Float64() (float64, error) }

func asString(v any) (string, bool) {
	switch s := v.(type) {
	case string:
		return s, true
	case nil:
		return "", false
	default:
		return fmt.Sprint(v), true
	}
}

func evalRange(rule Rule, obj DataObject) EvalResult {
	raw, present := fieldValue(obj, rule.Field)
	lo, loOK := paramFloat(rule, "min")
	hi, hiOK := paramFloat(rule, "max")
	val, valOK := toFloat(raw)
	if !present || !valOK || !loOK || !hiOK {
		msg := fmt.Sprintf("字段 %s 或区间边界不是数值", rule.Field)
		return EvalResult{Status: CellError, Error: msg, Detail: msg}
	}
	out := val < lo || val > hi
	hit := out
	detail := fmt.Sprintf("字段 %s=%v 超出区间 [%v,%v]=%t，命中=%t",
		rule.Field, formatNumber(val), formatNumber(lo), formatNumber(hi), out, hit)
	return EvalResult{Hit: hit, Status: CellEvaluated, Detail: detail}
}

func evalRegexMismatch(rule Rule, obj DataObject) EvalResult {
	pattern, _ := rule.Params["pattern"].(string)
	re, err := regexp.Compile(pattern)
	if err != nil {
		msg := fmt.Sprintf("正则表达式无效 %q: %v", pattern, err)
		return EvalResult{Status: CellError, Error: msg, Detail: msg}
	}
	raw, present := fieldValue(obj, rule.Field)
	s, isStr := asString(raw)
	if !present || (isStr && s == "") || raw == nil {
		detail := fmt.Sprintf("字段 %s 为空，跳过正则 %s 校验", rule.Field, OpRegexMismatch)
		return EvalResult{Status: CellSkipped, Detail: detail}
	}
	matched := re.MatchString(s)
	hit := !matched
	detail := fmt.Sprintf("字段 %s=%s 匹配 /%s/=%t（%s），命中=%t",
		rule.Field, s, pattern, matched, OpRegexMismatch, hit)
	return EvalResult{Hit: hit, Status: CellEvaluated, Detail: detail}
}

func evalEmpty(rule Rule, obj DataObject) EvalResult {
	raw, present := fieldValue(obj, rule.Field)
	isEmpty := true
	if present && raw != nil {
		if s, ok := raw.(string); ok {
			isEmpty = strings.TrimSpace(s) == ""
		} else if _, ok := toFloat(raw); ok {
			isEmpty = false
		} else {
			isEmpty = strings.TrimSpace(fmt.Sprint(raw)) == ""
		}
	}
	display := "<nil>"
	if present {
		display = fmt.Sprintf("%v", raw)
	}
	detail := fmt.Sprintf("字段 %s 为空=%t（实际值=%s）", rule.Field, isEmpty, display)
	return EvalResult{Hit: isEmpty, Status: CellEvaluated, Detail: detail}
}

func evalLenGt(rule Rule, obj DataObject) EvalResult {
	threshold, ok := paramInt(rule, "threshold")
	if !ok {
		msg := fmt.Sprintf("规则 %s 的 len_gt 阈值不是整数", rule.ID)
		return EvalResult{Status: CellError, Error: msg, Detail: msg}
	}
	raw, present := fieldValue(obj, rule.Field)
	s, ok := raw.(string)
	if !present || !ok {
		msg := fmt.Sprintf("字段 %s 不是文本，无法按 rune 计数", rule.Field)
		return EvalResult{Status: CellError, Error: msg, Detail: msg}
	}
	length := utf8.RuneCountInString(s)
	hit := length > threshold
	detail := fmt.Sprintf("字段 %s 长度=%d，阈值=%d（%s），命中=%t",
		rule.Field, length, threshold, OpLenGt, hit)
	return EvalResult{Hit: hit, Status: CellEvaluated, Detail: detail}
}

func evalEq(rule Rule, obj DataObject) EvalResult {
	want, hasWant := rule.Params["value"]
	if !hasWant {
		want, hasWant = rule.Params["threshold"]
	}
	raw, present := fieldValue(obj, rule.Field)
	if !present {
		detail := fmt.Sprintf("字段 %s 缺失，与阈值 %v 比较（%s），命中=false", rule.Field, want, OpEq)
		return EvalResult{Hit: false, Status: CellEvaluated, Detail: detail}
	}
	equal := valuesEqual(raw, want)
	// The eq operator models an exact-match (e.g. blacklist enum): equality
	// with the threshold is the violating hit.
	hit := equal
	detail := fmt.Sprintf("字段 %s=%v 与阈值 %v 比较（%s），命中=%t",
		rule.Field, raw, want, OpEq, hit)
	return EvalResult{Hit: hit, Status: CellEvaluated, Detail: detail}
}

func evalDependency(rule Rule, obj DataObject, upstream map[string]Cell) EvalResult {
	if len(rule.DependsOn) == 0 {
		return EvalResult{Status: CellError, Error: "dependency 规则缺少 dependsOn", Detail: "missing dependsOn"}
	}
	hit := false
	var hitting string
	var lastDetail string
	for _, depID := range rule.DependsOn {
		cell, ok := upstream[depID]
		if !ok {
			lastDetail = fmt.Sprintf("依赖规则 %s 尚无求值结果", depID)
			continue
		}
		if cell.Status == CellDisabled {
			detail := fmt.Sprintf("依赖规则 %s 已关闭，联动规则 %s 跳过", depID, rule.ID)
			return EvalResult{Status: CellSkipped, Detail: detail}
		}
		if cell.Status == CellError {
			return EvalResult{Status: CellError, Error: fmt.Sprintf("上游规则 %s 求值错误: %s", depID, cell.Error), Detail: cell.Detail}
		}
		if cell.Hit {
			hit = true
			hitting = depID
		}
		lastDetail = fmt.Sprintf("依赖规则 %s 在该对象上命中=%t", depID, cell.Hit)
	}
	if hitting != "" {
		return EvalResult{Hit: true, Status: CellEvaluated, Detail: fmt.Sprintf("依赖规则 %s 在该对象上命中=true", hitting)}
	}
	return EvalResult{Hit: hit, Status: CellEvaluated, Detail: lastDetail}
}

func valuesEqual(a, b any) bool {
	if af, aok := toFloat(a); aok {
		if bf, bok := toFloat(b); bok {
			return af == bf
		}
	}
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}

func paramFloat(rule Rule, key string) (float64, bool) {
	if rule.Params == nil {
		return 0, false
	}
	return toFloat(rule.Params[key])
}

func paramInt(rule Rule, key string) (int, bool) {
	f, ok := paramFloat(rule, key)
	if !ok {
		return 0, false
	}
	return int(f), true
}

// formatNumber renders integers without a trailing ".0" for report details.
func formatNumber(f float64) string {
	if f == float64(int64(f)) {
		return fmt.Sprintf("%d", int64(f))
	}
	return fmt.Sprintf("%v", f)
}
