package engine

import (
	"fmt"

	"ruledebugger/internal/expr"
)

// ConvertVars copies raw JSON-style variables into immutable expression
// values. The input map is never mutated.
func ConvertVars(raw map[string]any) (map[string]expr.Value, error) {
	out := make(map[string]expr.Value, len(raw))
	for name, val := range raw {
		v, err := convertValue(name, val)
		if err != nil {
			return nil, err
		}
		out[name] = v
	}
	return out, nil
}

func convertValue(name string, val any) (expr.Value, error) {
	switch v := val.(type) {
	case nil:
		return expr.String(""), nil
	case bool:
		return expr.Bool(v), nil
	case float64:
		return expr.Number(v), nil
	case float32:
		return expr.Number(float64(v)), nil
	case int:
		return expr.Number(float64(v)), nil
	case int64:
		return expr.Number(float64(v)), nil
	case string:
		return expr.String(v), nil
	default:
		return expr.Value{}, fmt.Errorf("变量 %s 的类型 %T 不受支持", name, val)
	}
}

// VarsToJSON converts expression values back into JSON-friendly values for
// echoing the effective variable snapshot in responses.
func VarsToJSON(vars map[string]expr.Value) map[string]any {
	out := make(map[string]any, len(vars))
	for name, v := range vars {
		switch {
		case v.IsNumber():
			n, _ := v.Number()
			out[name] = n
		case v.IsString():
			s, _ := v.StringVal()
			out[name] = s
		case v.IsBool():
			b, _ := v.BoolVal()
			out[name] = b
		}
	}
	return out
}
