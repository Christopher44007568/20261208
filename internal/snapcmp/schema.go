package snapcmp

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// ValidationResult 是快照文档的校验结果：
// State 永远是字段完整的清洗状态（损坏字段回退默认值，便于继续对比），
// Issues 逐条给出损坏字段的精确路径。
type ValidationResult struct {
	OK           bool         `json:"ok"`
	State        PageState    `json:"state"`
	Issues       []FieldIssue `json:"issues"`
	CorruptPaths []string     `json:"corruptPaths"`
}

// ValidateJSON 解析并校验一份快照 JSON 字节。
// JSON 语法错误也会定位到文档根路径 "$"。
func ValidateJSON(data []byte) ValidationResult {
	var raw any
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return ValidationResult{
			OK:    false,
			State: DefaultState(),
			Issues: []FieldIssue{{
				Path:    "$",
				Code:    "json_syntax",
				Message: "JSON 解析失败：" + err.Error(),
			}},
			CorruptPaths: []string{"$"},
		}
	}
	return ValidateDocument(raw)
}

// ValidateDocument 对已解码的快照文档做逐字段校验。
// 接受两种形态：完整信封 {id,label,state:{...}} 或直接就是 PageState。
func ValidateDocument(raw any) ValidationResult {
	res := ValidationResult{State: DefaultState(), Issues: []FieldIssue{}}
	root, ok := raw.(map[string]any)
	if !ok {
		res.Issues = append(res.Issues, FieldIssue{
			Path: "$", Code: "not_object",
			Message: "快照文档必须是 JSON 对象，实际类型为 " + jsonTypeName(raw),
			Value:   raw,
		})
		res.CorruptPaths = []string{"$"}
		return res
	}

	stateMap, hasState := root["state"].(map[string]any)
	if !hasState {
		if _, isEnvelope := root["schemaVersion"]; isEnvelope || root["id"] != nil || root["createdAt"] != nil {
			res.Issues = append(res.Issues, FieldIssue{
				Path: "state", Code: "missing",
				Message: "快照缺少 state 对象，无法读取页面状态",
			})
			stateMap = map[string]any{}
		} else {
			// 文档本身就是页面状态。
			stateMap = root
		}
	}

	corruptSet := map[string]bool{}
	for _, def := range FieldDefs {
		value, present := lookupPath(stateMap, def.Path)
		if !present || value == nil {
			res.Issues = append(res.Issues, FieldIssue{
				Path: def.Path, Label: def.Label, Code: "missing",
				Message: fmt.Sprintf("缺少字段「%s」（%s）", def.Label, def.Path),
			})
			corruptSet[def.Path] = true
			continue
		}
		if issue := validateField(def, value); issue != nil {
			res.Issues = append(res.Issues, *issue)
			corruptSet[def.Path] = true
			if issue.Path != def.Path {
				corruptSet[issue.Path] = true
			}
			continue
		}
		assignValidated(&res.State, def, value)
	}

	res.OK = len(res.Issues) == 0
	for p := range corruptSet {
		res.CorruptPaths = append(res.CorruptPaths, p)
	}
	sort.Strings(res.CorruptPaths)
	if res.Issues == nil {
		res.Issues = []FieldIssue{}
	}
	return res
}

// lookupPath 按点分路径在 map 中取值；route.query 这类 map 字段整体返回。
func lookupPath(m map[string]any, path string) (any, bool) {
	cur := m
	segments := strings.Split(path, ".")
	for i, seg := range segments {
		v, ok := cur[seg]
		if !ok || v == nil {
			return nil, false
		}
		if i == len(segments)-1 {
			return v, true
		}
		next, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		cur = next
	}
	return nil, false
}

func validateField(def FieldDef, value any) *FieldIssue {
	switch def.Type {
	case "string":
		s, ok := value.(string)
		if !ok {
			return issue(def, def.Path, "wrong_type",
				fmt.Sprintf("「%s」必须是字符串，实际是 %s", def.Label, jsonTypeName(value)), value)
		}
		if def.MaxLen > 0 && len([]rune(s)) > def.MaxLen {
			return issue(def, def.Path, "too_long",
				fmt.Sprintf("「%s」长度 %d 超过上限 %d", def.Label, len([]rune(s)), def.MaxLen), value)
		}
		if len(def.Enum) > 0 && !contains(def.Enum, s) {
			return issue(def, def.Path, "invalid_enum",
				fmt.Sprintf("「%s」取值 %q 不在允许范围 %s", def.Label, s, enumText(def.Enum)), value)
		}
		if def.Path == "route.hash" && (!strings.HasPrefix(s, "#/") || strings.TrimSpace(s) == "#/") {
			return issue(def, def.Path, "bad_format",
				"路由 Hash 必须以 #/ 开头，例如 #/orders", value)
		}
		if def.Path == "route.path" && !strings.HasPrefix(s, "/") {
			return issue(def, def.Path, "bad_format",
				"路由路径必须以 / 开头，例如 /orders", value)
		}
		return nil
	case "int":
		n, ok := toInt(value)
		if !ok {
			return issue(def, def.Path, "wrong_type",
				fmt.Sprintf("「%s」必须是整数，实际是 %s", def.Label, jsonTypeName(value)), value)
		}
		if float64(n) < def.Min || float64(n) > def.Max {
			return issue(def, def.Path, "out_of_range",
				fmt.Sprintf("「%s」值 %d 超出允许范围 [%g, %g]", def.Label, n, def.Min, def.Max), value)
		}
		return nil
	case "stringArray":
		arr, ok := value.([]any)
		if !ok {
			return issue(def, def.Path, "wrong_type",
				fmt.Sprintf("「%s」必须是字符串数组，实际是 %s", def.Label, jsonTypeName(value)), value)
		}
		for i, item := range arr {
			if _, ok := item.(string); !ok {
				path := fmt.Sprintf("%s[%d]", def.Path, i)
				return &FieldIssue{
					Path: path, Label: def.Label, Code: "wrong_type",
					Message: fmt.Sprintf("「%s」第 %d 项必须是展开项 ID 字符串，实际是 %s",
						def.Label, i+1, jsonTypeName(item)),
					Value: item,
				}
			}
		}
		return nil
	case "stringMap":
		mp, ok := value.(map[string]any)
		if !ok {
			return issue(def, def.Path, "wrong_type",
				fmt.Sprintf("「%s」必须是键值对象，实际是 %s", def.Label, jsonTypeName(value)), value)
		}
		keys := make([]string, 0, len(mp))
		for k := range mp {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if _, ok := mp[k].(string); !ok {
				path := def.Path + "." + k
				return &FieldIssue{
					Path: path, Label: def.Label, Code: "wrong_type",
					Message: fmt.Sprintf("「%s」查询参数 %q 的值必须是字符串，实际是 %s",
						def.Label, k, jsonTypeName(mp[k])),
					Value: mp[k],
				}
			}
		}
		return nil
	}
	return nil
}

func issue(def FieldDef, path, code, msg string, value any) *FieldIssue {
	return &FieldIssue{Path: path, Label: def.Label, Code: code, Message: msg, Value: value}
}

// assignValidated 把通过校验的值写入清洗状态。
func assignValidated(st *PageState, def FieldDef, value any) {
	switch def.Path {
	case "route.hash":
		st.Route.Hash = value.(string)
	case "route.path":
		st.Route.Path = value.(string)
	case "route.query":
		mp := value.(map[string]any)
		st.Route.Query = make(map[string]string, len(mp))
		for k, v := range mp {
			st.Route.Query[k] = v.(string)
		}
	case "filters.keyword":
		st.Filters.Keyword = value.(string)
	case "filters.status":
		st.Filters.Status = value.(string)
	case "filters.channel":
		st.Filters.Channel = value.(string)
	case "expanded":
		arr := value.([]any)
		st.Expanded = make([]string, 0, len(arr))
		for _, item := range arr {
			st.Expanded = append(st.Expanded, item.(string))
		}
	case "formDraft.customer":
		st.FormDraft.Customer = value.(string)
	case "formDraft.product":
		st.FormDraft.Product = value.(string)
	case "formDraft.quantity":
		n, _ := toInt(value)
		st.FormDraft.Quantity = n
	case "formDraft.priority":
		st.FormDraft.Priority = value.(string)
	case "formDraft.note":
		st.FormDraft.Note = value.(string)
	case "scroll.worklist":
		n, _ := toInt(value)
		st.Scroll.Worklist = n
	case "scroll.page":
		n, _ := toInt(value)
		st.Scroll.Page = n
	}
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) {
			return 0, false
		}
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			return 0, false
		}
		return int(i), true
	}
	return 0, false
}

func jsonTypeName(v any) string {
	if v == nil {
		return "null"
	}
	switch v.(type) {
	case string:
		return "字符串"
	case float64, int, int64, json.Number:
		return "数字"
	case bool:
		return "布尔"
	case []any:
		return "数组"
	case map[string]any:
		return "对象"
	default:
		return fmt.Sprintf("%T", v)
	}
}

func contains(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

func enumText(enum []string) string {
	parts := make([]string, 0, len(enum))
	for _, e := range enum {
		if e == "" {
			parts = append(parts, "空字符串(全部)")
			continue
		}
		parts = append(parts, e)
	}
	return strings.Join(parts, " / ")
}
