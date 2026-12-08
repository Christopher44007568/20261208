package builder

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type Engine struct {
	fields  map[string]Field
	records []Record
	groups  map[string]Node
}

func NewEngine(data SampleData) *Engine {
	fieldMap := make(map[string]Field, len(data.Fields))
	for _, field := range data.Fields {
		fieldMap[field.Key] = field
	}
	groups := make(map[string]Node)
	var collectGroups func(Node)
	collectGroups = func(node Node) {
		if node.Kind == "group" {
			groups[node.ID] = node
		}
		for _, child := range node.Children {
			collectGroups(child)
		}
	}
	collectGroups(data.QueryRootForEngine())
	return &Engine{fields: fieldMap, records: data.Records, groups: groups}
}

func (d SampleData) QueryRootForEngine() Node { return Node{} }

func EvaluateQuery(data SampleData, query Query) Result {
	engine := NewEngine(data)
	engine.groups = make(map[string]Node)
	var collect func(Node)
	collect = func(node Node) {
		if node.Kind == "group" {
			engine.groups[node.ID] = node
		}
		for _, child := range node.Children {
			collect(child)
		}
	}
	collect(query.Root)

	validation := ValidateQueryWithFields(query, data.Fields)
	result := Result{
		Total:       len(data.Records),
		MatchedIDs:  []string{},
		Rows:        []Record{},
		Diagnostics: validation.Diagnostics,
		Validation:  validation,
		Blocked:     len(validation.CyclePaths) > 0,
	}
	if result.Blocked {
		return result
	}

	for _, record := range data.Records {
		stack := map[string]bool{}
		if engine.evalNode(query.Root, record, stack) {
			id, _ := record["id"].(string)
			result.MatchedIDs = append(result.MatchedIDs, id)
			result.Rows = append(result.Rows, record)
		}
	}
	result.Count = len(result.MatchedIDs)
	return result
}

func (e *Engine) evalNode(node Node, record Record, stack map[string]bool) bool {
	switch node.Kind {
	case "condition":
		return e.evalCondition(node, record)
	case "reference":
		target, ok := e.groups[node.RefID]
		if !ok || stack[node.RefID] {
			return false
		}
		stack[node.RefID] = true
		defer delete(stack, node.RefID)
		return e.evalNode(target, record, stack)
	case "group":
		if len(node.Children) == 0 {
			return false
		}
		if node.Logic == "or" {
			for _, child := range node.Children {
				if e.evalNode(child, record, stack) {
					return true
				}
			}
			return false
		}
		for _, child := range node.Children {
			if !e.evalNode(child, record, stack) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func asNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, !math.IsNaN(typed) && !math.IsInf(typed, 0)
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return 0, false
		}
		parsed, err := strconv.ParseFloat(trimmed, 64)
		return parsed, err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0)
	default:
		return 0, false
	}
}

func asDate(value any) (time.Time, bool) {
	switch typed := value.(type) {
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return time.Time{}, false
		}
		for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02 15:04:05"} {
			if parsed, err := time.Parse(layout, trimmed); err == nil {
				return parsed, true
			}
		}
		return time.Time{}, false
	case time.Time:
		return typed, !typed.IsZero()
	default:
		return time.Time{}, false
	}
}

func asText(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func containsText(actual, expected any, operator string) bool {
	left := asText(actual)
	right := asText(expected)
	switch operator {
	case "eq":
		return left == right
	case "neq":
		return left != right
	case "contains":
		return strings.Contains(left, right)
	case "not_contains":
		return !strings.Contains(left, right)
	case "starts_with":
		return strings.HasPrefix(left, right)
	case "ends_with":
		return strings.HasSuffix(left, right)
	default:
		return false
	}
}

func (e *Engine) evalCondition(node Node, record Record) bool {
	field, ok := e.fields[node.Field]
	if !ok {
		return false
	}
	actual := record[node.Field]

	if node.Operator == "is_empty" {
		return isBlank(actual)
	}
	if node.Operator == "not_empty" {
		return !isBlank(actual)
	}

	switch field.Type {
	case "number":
		return e.evalNumber(node, actual)
	case "date":
		return e.evalDate(node, actual)
	case "tags":
		tags := stringSlice(actual)
		wanted := asText(node.Value)
		has := false
		for _, tag := range tags {
			if tag == wanted {
				has = true
				break
			}
		}
		if node.Operator == "not_contains" {
			return !has
		}
		return has
	case "enum":
		current := asText(actual)
		switch node.Operator {
		case "in":
			return containsString(node.Values, current)
		case "not_in":
			return !containsString(node.Values, current)
		default:
			return containsText(current, node.Value, node.Operator)
		}
	default:
		return containsText(actual, node.Value, node.Operator)
	}
}

func isBlank(value any) bool {
	if value == nil {
		return true
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case []string:
		return len(typed) == 0
	default:
		return false
	}
}

func stringSlice(value any) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			result = append(result, asText(item))
		}
		return result
	default:
		return nil
	}
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func (e *Engine) evalNumber(node Node, actualValue any) bool {
	actual, ok := asNumber(actualValue)
	if !ok {
		return false
	}
	if node.Operator == "between" {
		min, minOK := asNumber(node.Min)
		max, maxOK := asNumber(node.Max)
		if !minOK || !maxOK {
			return false
		}
		return actual >= min && actual <= max
	}
	expected, ok := asNumber(node.Value)
	if !ok {
		return false
	}
	switch node.Operator {
	case "eq":
		return actual == expected
	case "neq":
		return actual != expected
	case "gt":
		return actual > expected
	case "gte":
		return actual >= expected
	case "lt":
		return actual < expected
	case "lte":
		return actual <= expected
	default:
		return false
	}
}

func (e *Engine) evalDate(node Node, actualValue any) bool {
	actual, ok := asDate(actualValue)
	if !ok {
		return false
	}
	if node.Operator == "between" {
		min, minOK := asDate(node.Min)
		max, maxOK := asDate(node.Max)
		if !minOK || !maxOK {
			return false
		}
		return !actual.Before(min) && !actual.After(max)
	}
	expected, ok := asDate(node.Value)
	if !ok {
		return false
	}
	switch node.Operator {
	case "eq":
		return actual.Equal(expected)
	case "gt":
		return actual.After(expected)
	case "gte":
		return !actual.Before(expected)
	case "lt":
		return actual.Before(expected)
	case "lte":
		return !actual.After(expected)
	default:
		return false
	}
}
