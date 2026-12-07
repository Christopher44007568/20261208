package expr

import "fmt"

// Eval evaluates a parsed node against a variable map. The map is never
// mutated, which keeps rule data and original variables untouched.
func Eval(node Node, vars map[string]Value) (Value, error) {
	switch n := node.(type) {
	case LiteralNode:
		return n.Value, nil
	case VariableNode:
		v, ok := vars[n.Name]
		if !ok {
			return Value{}, fmt.Errorf("变量 %q 未定义", n.Name)
		}
		return v, nil
	case UnaryNode:
		v, err := Eval(n.Expr, vars)
		if err != nil {
			return Value{}, err
		}
		return evalUnary(n.Op, v)
	case BinaryNode:
		return evalBinary(n, vars)
	}
	return Value{}, fmt.Errorf("未知表达式节点")
}

func evalUnary(op string, v Value) (Value, error) {
	switch op {
	case "!":
		return Bool(!v.truthy()), nil
	case "-":
		num, err := v.Number()
		if err != nil {
			return Value{}, err
		}
		return Number(-num), nil
	}
	return Value{}, fmt.Errorf("不支持的一元运算符 %q", op)
}

func evalBinary(n BinaryNode, vars map[string]Value) (Value, error) {
	if n.Op == "&&" {
		l, err := Eval(n.LHS, vars)
		if err != nil {
			return Value{}, err
		}
		if !l.truthy() {
			return Bool(false), nil
		}
		r, err := Eval(n.RHS, vars)
		if err != nil {
			return Value{}, err
		}
		return Bool(r.truthy()), nil
	}
	if n.Op == "||" {
		l, err := Eval(n.LHS, vars)
		if err != nil {
			return Value{}, err
		}
		if l.truthy() {
			return Bool(true), nil
		}
		r, err := Eval(n.RHS, vars)
		if err != nil {
			return Value{}, err
		}
		return Bool(r.truthy()), nil
	}

	left, err := Eval(n.LHS, vars)
	if err != nil {
		return Value{}, err
	}
	right, err := Eval(n.RHS, vars)
	if err != nil {
		return Value{}, err
	}

	switch n.Op {
	case "+", "-", "*", "/":
		return evalArithmetic(n.Op, left, right)
	case ">", "<", ">=", "<=", "==", "!=":
		return evalCompare(n.Op, left, right)
	}
	return Value{}, fmt.Errorf("不支持的运算符 %q", n.Op)
}

func evalArithmetic(op string, a, b Value) (Value, error) {
	x, err := a.Number()
	if err != nil {
		return Value{}, err
	}
	y, err := b.Number()
	if err != nil {
		return Value{}, err
	}
	switch op {
	case "+":
		return Number(x + y), nil
	case "-":
		return Number(x - y), nil
	case "*":
		return Number(x * y), nil
	case "/":
		if y == 0 {
			return Value{}, fmt.Errorf("除数不能为 0")
		}
		return Number(x / y), nil
	}
	return Value{}, fmt.Errorf("不支持的算术运算符 %q", op)
}

func evalCompare(op string, a, b Value) (Value, error) {
	if a.typ != b.typ {
		return Value{}, fmt.Errorf("类型不匹配，无法比较 %s 与 %s", a.typeName(), b.typeName())
	}
	cmp, err := compareValue(a, b)
	if err != nil {
		return Value{}, err
	}
	switch op {
	case ">":
		return Bool(cmp > 0), nil
	case "<":
		return Bool(cmp < 0), nil
	case ">=":
		return Bool(cmp >= 0), nil
	case "<=":
		return Bool(cmp <= 0), nil
	case "==":
		return Bool(cmp == 0), nil
	case "!=":
		return Bool(cmp != 0), nil
	}
	return Value{}, fmt.Errorf("不支持的比较运算符 %q", op)
}

func compareValue(a, b Value) (int, error) {
	switch a.typ {
	case vNum:
		x, _ := a.Number()
		y, _ := b.Number()
		switch {
		case x < y:
			return -1, nil
		case x > y:
			return 1, nil
		default:
			return 0, nil
		}
	case vStr:
		x, _ := a.StringVal()
		y, _ := b.StringVal()
		switch {
		case x < y:
			return -1, nil
		case x > y:
			return 1, nil
		default:
			return 0, nil
		}
	case vBool:
		x, _ := a.BoolVal()
		y, _ := b.BoolVal()
		switch {
		case x == y:
			return 0, nil
		case !x && y:
			return -1, nil
		default:
			return 1, nil
		}
	}
	return 0, fmt.Errorf("无法比较的类型 %s", a.typeName())
}

// EvaluateString is a convenience helper for engine node evaluation.
func EvaluateString(src string, vars map[string]Value) (Value, error) {
	node, err := Parse(src)
	if err != nil {
		return Value{}, err
	}
	return Eval(node, vars)
}
