package builder

import (
	"fmt"
	"strings"
)

type referenceInfo struct {
	node    Node
	path    string
	ownerID string
}

type cycleEdge struct {
	from  string
	to    string
	refID string
	path  string
}

func ValidateQuery(query Query) Validation {
	return ValidateQueryWithFields(query, nil)
}

func ValidateQueryWithFields(query Query, fields []Field) Validation {
	fieldMap := make(map[string]Field, len(fields))
	for _, field := range fields {
		fieldMap[field.Key] = field
	}
	validation := Validation{Valid: true, Diagnostics: []Diagnostic{}}
	add := func(diagnostic Diagnostic) {
		if diagnostic.Severity == "" {
			diagnostic.Severity = "error"
		}
		validation.Diagnostics = append(validation.Diagnostics, diagnostic)
	}

	if query.Root.Kind != "group" || query.Root.ID == "" {
		add(Diagnostic{Code: "missing_root", Path: "$", Message: "查询缺少有效根分组。"})
		validation.ErrorCount = 1
		validation.Valid = false
		return validation
	}

	var references []referenceInfo
	var walk func(Node, string, string)
	walk = func(node Node, path string, ownerID string) {
		switch node.Kind {
		case "group":
			if node.Logic != "and" && node.Logic != "or" {
				add(Diagnostic{Code: "invalid_logic", NodeID: node.ID, Path: path, Message: fmt.Sprintf("分组关系 %q 无效，只支持 AND/OR。", node.Logic)})
			}
			if len(node.Children) == 0 {
				add(Diagnostic{
					Code: "empty_group", NodeID: node.ID, Path: path,
					Message:    fmt.Sprintf("空分组位于 %s（节点 %s），其中没有字段条件或子分组。", path, node.ID),
					Suggestion: "添加条件、嵌套分组或引用分组；也可以删除该空分组。",
				})
			}
			for index, child := range node.Children {
				walk(child, fmt.Sprintf("%s.children[%d]", path, index), node.ID)
			}
		case "condition":
			validateConditionGo(node, path, fieldMap, add)
		case "reference":
			references = append(references, referenceInfo{node: node, path: path, ownerID: ownerID})
			if strings.TrimSpace(node.RefID) == "" {
				add(Diagnostic{Code: "missing_reference", NodeID: node.ID, Path: path, Message: "引用节点没有选择目标分组。"})
			}
		}
	}
	walk(query.Root, "root", "")

	groups := map[string]Node{}
	groupOrder := []string{}
	var collectGroups func(Node)
	collectGroups = func(node Node) {
		if node.Kind == "group" {
			groups[node.ID] = node
			groupOrder = append(groupOrder, node.ID)
		}
		for _, child := range node.Children {
			collectGroups(child)
		}
	}
	collectGroups(query.Root)

	adjacency := map[string][]cycleEdge{}
	for _, ref := range references {
		if ref.node.RefID == "" {
			continue
		}
		if _, ok := groups[ref.node.RefID]; !ok {
			add(Diagnostic{
				Code: "missing_reference_target", NodeID: ref.node.ID, Path: ref.path,
				Message:    fmt.Sprintf("引用目标分组 %s 不存在。", ref.node.RefID),
				Suggestion: "选择当前树中存在的分组。",
			})
			continue
		}
		edge := cycleEdge{from: ref.ownerID, to: ref.node.RefID, refID: ref.node.ID, path: ref.path}
		adjacency[ref.ownerID] = append(adjacency[ref.ownerID], edge)
	}

	colors := map[string]int{}
	groupStack := []string{}
	edgeStack := []cycleEdge{}
	var detect func(string)
	detect = func(groupID string) {
		colors[groupID] = 1
		groupStack = append(groupStack, groupID)
		for _, edge := range adjacency[groupID] {
			switch colors[edge.to] {
			case 1:
				start := 0
				for index, id := range groupStack {
					if id == edge.to {
						start = index
						break
					}
				}
				cycleGroups := append(append([]string{}, groupStack[start:]...), edge.to)
				cycleEdges := append(append([]cycleEdge{}, edgeStack[start:]...), edge)
				closing := cycleEdges[len(cycleEdges)-1]
				validation.CyclePaths = append(validation.CyclePaths, cycleGroups)
				add(Diagnostic{
					Code:       "cyclic_dependency",
					NodeID:     closing.refID,
					Path:       closing.path,
					Message:    fmt.Sprintf("检测到组间循环依赖：%s；环在引用节点 %s（%s）闭合。", strings.Join(cycleGroups, " → "), closing.refID, closing.path),
					Suggestion: "断开一个引用，或把被引用分组直接嵌套到当前树。",
				})
			case 0:
				edgeStack = append(edgeStack, edge)
				detect(edge.to)
				edgeStack = edgeStack[:len(edgeStack)-1]
			}
		}
		groupStack = groupStack[:len(groupStack)-1]
		colors[groupID] = 2
	}
	for _, groupID := range groupOrder {
		if colors[groupID] == 0 {
			detect(groupID)
		}
	}

	for _, diagnostic := range validation.Diagnostics {
		if diagnostic.Severity == "error" {
			validation.ErrorCount++
		}
	}
	validation.Valid = validation.ErrorCount == 0
	return validation
}

func operatorSupported(fieldType, operator string) bool {
	sets := map[string]map[string]bool{
		"number": {"eq": true, "neq": true, "gt": true, "gte": true, "lt": true, "lte": true, "between": true},
		"date":   {"eq": true, "gt": true, "gte": true, "lt": true, "lte": true, "between": true},
		"enum":   {"eq": true, "neq": true, "in": true, "not_in": true},
		"tags":   {"contains": true, "not_contains": true, "is_empty": true, "not_empty": true},
		"text":   {"eq": true, "neq": true, "contains": true, "not_contains": true, "starts_with": true, "ends_with": true, "is_empty": true, "not_empty": true},
	}
	if fieldType == "" {
		fieldType = "text"
	}
	return sets[fieldType][operator]
}

func validateConditionGo(node Node, path string, fields map[string]Field, add func(Diagnostic)) {
	field, known := fields[node.Field]
	if !known {
		add(Diagnostic{Code: "unknown_field", NodeID: node.ID, Path: path, Message: fmt.Sprintf("字段 %s 不在本地样例字段表中。", node.Field), Suggestion: "请重新选择有效字段。"})
		return
	}
	if !operatorSupported(field.Type, node.Operator) {
		add(Diagnostic{Code: "operator_field_conflict", NodeID: node.ID, Path: path, Message: fmt.Sprintf("运算符 %q 与字段 %q 的类型不兼容。", node.Operator, field.Label), Suggestion: "请选择该字段支持的运算符。"})
	}

	if node.Operator == "between" {
		min, minOK := asNumber(node.Min)
		max, maxOK := asNumber(node.Max)
		if strings.TrimSpace(asText(node.Min)) == "" {
			add(Diagnostic{Code: "missing_range_bound", NodeID: node.ID, Path: path, FieldPath: path + ".min", Message: field.Label + "数值区间缺少下界。"})
		} else if !minOK && field.Type == "number" {
			add(Diagnostic{Code: "invalid_number", NodeID: node.ID, Path: path, FieldPath: path + ".min", Message: fmt.Sprintf("%s区间下界 %q 不是有效数值。", field.Label, asText(node.Min))})
		} else if field.Type == "date" {
			if _, ok := asDate(node.Min); !ok {
				add(Diagnostic{Code: "invalid_date", NodeID: node.ID, Path: path, FieldPath: path + ".min", Message: fmt.Sprintf("%s区间下界日期 %q 无效。", field.Label, asText(node.Min))})
			}
		}
		if strings.TrimSpace(asText(node.Max)) == "" {
			add(Diagnostic{Code: "missing_range_bound", NodeID: node.ID, Path: path, FieldPath: path + ".max", Message: field.Label + "数值区间缺少上界。"})
		} else if !maxOK && field.Type == "number" {
			add(Diagnostic{Code: "invalid_number", NodeID: node.ID, Path: path, FieldPath: path + ".max", Message: fmt.Sprintf("%s区间上界 %q 不是有效数值。", field.Label, asText(node.Max))})
		} else if field.Type == "date" {
			if _, ok := asDate(node.Max); !ok {
				add(Diagnostic{Code: "invalid_date", NodeID: node.ID, Path: path, FieldPath: path + ".max", Message: fmt.Sprintf("%s区间上界日期 %q 无效。", field.Label, asText(node.Max))})
			}
		}
		if minOK && maxOK && min > max && field.Type == "number" {
			add(Diagnostic{Code: "range_reversed", NodeID: node.ID, Path: path, FieldPath: path + ".min", Message: fmt.Sprintf("%s区间反向：下界 %v 大于上界 %v。", field.Label, node.Min, node.Max)})
		}
		return
	}

	if node.Operator == "in" || node.Operator == "not_in" {
		if len(node.Values) == 0 {
			add(Diagnostic{Code: "empty_value_list", NodeID: node.ID, Path: path, FieldPath: path + ".values", Message: field.Label + "的枚举多选没有选择任何值。"})
		}
		return
	}
	if node.Operator == "is_empty" || node.Operator == "not_empty" {
		return
	}
	if strings.TrimSpace(asText(node.Value)) == "" {
		add(Diagnostic{Code: "missing_value", NodeID: node.ID, Path: path, FieldPath: path + ".value", Message: fmt.Sprintf("%s的%s条件缺少比较值。", field.Label, node.Operator)})
	} else if field.Type == "number" {
		if _, ok := asNumber(node.Value); !ok {
			add(Diagnostic{Code: "invalid_number", NodeID: node.ID, Path: path, FieldPath: path + ".value", Message: fmt.Sprintf("%s条件值 %q 不是有效数值。", field.Label, asText(node.Value))})
		}
	} else if field.Type == "date" {
		if _, ok := asDate(node.Value); !ok {
			add(Diagnostic{Code: "invalid_date", NodeID: node.ID, Path: path, FieldPath: path + ".value", Message: fmt.Sprintf("%s日期值 %q 无效。", field.Label, asText(node.Value))})
		}
	}
}
