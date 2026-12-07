package engine

import (
	"fmt"
	"math"
)

type scope map[string]any

type evaluator struct {
	scopes     []scope
	iterations int
	budget     int
}

func newEvaluator(data map[string]any, budget int) *evaluator {
	return &evaluator{scopes: []scope{scope(data)}, budget: budget}
}

func (e *evaluator) bind(name string, value any) {
	e.scopes = append(e.scopes, scope{name: value})
}

func (e *evaluator) unbind() {
	e.scopes = e.scopes[:len(e.scopes)-1]
}

func (e *evaluator) lookup(p *PathExpr) (any, error) {
	var current any
	found := false
	for i := len(e.scopes) - 1; i >= 0; i-- {
		if v, ok := e.scopes[i][p.Name]; ok {
			current, found = v, true
			break
		}
	}
	if !found {
		return nil, runtimeError(0, 0, p.Name, "undefined variable "+p.Name)
	}
	for _, key := range p.Keys[1:] {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, runtimeError(0, 0, p.Name,
				fmt.Sprintf("cannot read property %q from non-object", key))
		}
		v, ok := m[key]
		if !ok {
			return nil, runtimeError(0, 0, p.Name, "undefined property "+key)
		}
		current = v
	}
	return current, nil
}

func (e *evaluator) eval(expr Expr) (any, error) {
	switch x := expr.(type) {
	case *LiteralExpr:
		return x.Value, nil
	case *PathExpr:
		v, err := e.lookup(x)
		if err != nil {
			if re, ok := err.(*Error); ok {
				return nil, runtimeError(0, 0, x.Name, re.Reason)
			}
			return nil, err
		}
		return v, nil
	case *UnaryExpr:
		v, err := e.eval(x.Inner)
		if err != nil {
			return nil, err
		}
		switch x.Op {
		case "!":
			return !isTruthy(v), nil
		case "-":
			f, ok := toFloat(v)
			if !ok {
				return nil, runtimeError(x.Line, x.Col, x.Raw, "unary - requires a number")
			}
			return -f, nil
		}
	case *BinaryExpr:
		return e.evalBinary(x)
	}
	return nil, runtimeError(0, 0, "", "unknown expression")
}

func (e *evaluator) evalBinary(x *BinaryExpr) (any, error) {
	if x.Op == "&&" {
		l, err := e.eval(x.Left)
		if err != nil || !isTruthy(l) {
			return l, err
		}
		return e.eval(x.Right)
	}
	if x.Op == "||" {
		l, err := e.eval(x.Left)
		if err != nil || isTruthy(l) {
			return l, err
		}
		return e.eval(x.Right)
	}
	left, err := e.eval(x.Left)
	if err != nil {
		return nil, err
	}
	right, err := e.eval(x.Right)
	if err != nil {
		return nil, err
	}
	switch x.Op {
	case "==":
		return looseEquals(left, right), nil
	case "!=":
		return !looseEquals(left, right), nil
	case "+", "-", "*", "/", "%":
		return arith(x, left, right)
	case ">", "<", ">=", "<=":
		return compare(x, left, right)
	}
	return nil, runtimeError(x.Line, x.Col, x.Raw, "unknown operator "+x.Op)
}

func arith(x *BinaryExpr, left, right any) (any, error) {
	if x.Op == "+" {
		if ls, lok := left.(string); lok {
			if rs, rok := right.(string); rok {
				return ls + rs, nil
			}
		}
	}
	lf, lok := toFloat(left)
	rf, rok := toFloat(right)
	if !lok || !rok {
		return nil, runtimeError(x.Line, x.Col, x.Raw,
			"operator "+x.Op+" requires numeric operands")
	}
	var result float64
	switch x.Op {
	case "+":
		result = lf + rf
	case "-":
		result = lf - rf
	case "*":
		result = lf * rf
	case "/":
		if rf == 0 {
			return nil, runtimeError(x.Line, x.Col, x.Raw, "division by zero")
		}
		result = lf / rf
	case "%":
		if rf == 0 {
			return nil, runtimeError(x.Line, x.Col, x.Raw, "modulo by zero")
		}
		result = math.Mod(lf, rf)
	}
	return result, nil
}

func compare(x *BinaryExpr, left, right any) (any, error) {
	lf, lok := toFloat(left)
	rf, rok := toFloat(right)
	if !lok || !rok {
		return nil, runtimeError(x.Line, x.Col, x.Raw,
			"comparison "+x.Op+" requires numeric operands")
	}
	switch x.Op {
	case ">":
		return lf > rf, nil
	case "<":
		return lf < rf, nil
	case ">=":
		return lf >= rf, nil
	default:
		return lf <= rf, nil
	}
}

func isTruthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t != ""
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	default:
		return true
	}
}

func looseEquals(left, right any) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	if lb, ok := left.(bool); ok {
		if rb, ok := right.(bool); ok {
			return lb == rb
		}
	}
	if lf, ok := toFloat(left); ok {
		if rf, ok := toFloat(right); ok {
			return lf == rf
		}
	}
	return fmt.Sprint(left) == fmt.Sprint(right)
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case bool:
		if t {
			return 1, true
		}
		return 0, true
	default:
		return 0, false
	}
}
