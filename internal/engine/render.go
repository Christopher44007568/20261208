package engine

import (
	"fmt"
	"html"
	"strconv"
	"strings"
)

const DefaultLoopBudget = 10000

// RenderOptions controls a single render.
type RenderOptions struct {
	LoopBudget int
}

// Render parses and renders src against data. On success it returns the
// rendered (pre-sanitization) string. On a template error the error carries
// the source line and expression. A loop budget stop returns the partial
// output together with a *LoopBudgetError so the caller can still display it.
func Render(src string, data map[string]any, opts RenderOptions) (string, error) {
	if opts.LoopBudget <= 0 {
		opts.LoopBudget = DefaultLoopBudget
	}
	body, err := Parse(src)
	if err != nil {
		return "", err
	}
	ev := newEvaluator(data, opts.LoopBudget)
	var sb strings.Builder
	err = renderStatements(ev, body, &sb)
	if err != nil {
		// Partial output is intentionally preserved for budget exhaustion.
		return sb.String(), err
	}
	return sb.String(), nil
}

func renderStatements(ev *evaluator, stmts []Statement, sb *strings.Builder) error {
	for _, stmt := range stmts {
		if err := renderNode(ev, stmt, sb); err != nil {
			return err
		}
	}
	return nil
}

func renderNode(ev *evaluator, stmt Statement, sb *strings.Builder) error {
	switch node := stmt.(type) {
	case *TextNode:
		sb.WriteString(node.Text)
	case *VarNode:
		value, err := ev.eval(node.Expr)
		if err != nil {
			return locateEvalError(err, node.Line, node.Col, node.Raw)
		}
		sb.WriteString(formatValue(value))
	case *IfNode:
		for _, branch := range node.Branches {
			if branch.Cond == nil {
				return renderStatements(ev, branch.Body, sb)
			}
			cond, err := ev.eval(branch.Cond)
			if err != nil {
				return locateEvalError(err, branch.Line, 0, "")
			}
			if isTruthy(cond) {
				return renderStatements(ev, branch.Body, sb)
			}
		}
	case *EachNode:
		value, err := ev.eval(node.List)
		if err != nil {
			return locateEvalError(err, node.Line, node.HeadCol, "")
		}
		items, ok := value.([]any)
		if !ok {
			return runtimeError(node.Line, node.HeadCol, "",
				"each requires an array, got "+typeName(value))
		}
		for _, item := range items {
			if ev.iterations >= ev.budget {
				return &LoopBudgetError{Iterations: ev.iterations, Budget: ev.budget}
			}
			ev.iterations++
			ev.bind(node.VarName, item)
			err := renderStatements(ev, node.Body, sb)
			ev.unbind()
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func locateEvalError(err error, line, col int, raw string) error {
	re, ok := err.(*Error)
	if !ok {
		return err
	}
	if re.Line == 0 {
		re.Line = line
	}
	if re.Col == 0 {
		re.Col = col
	}
	if re.Expr == "" {
		re.Expr = raw
	}
	if re.Kind == "" {
		re.Kind = "runtime"
	}
	return re
}

// formatValue stringifies an evaluated value. All interpolation is
// HTML-escaped, so injected markup can never become executable nodes.
func formatValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return html.EscapeString(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case float64:
		return formatNumber(t)
	default:
		return html.EscapeString(fmt.Sprint(v))
	}
}

func formatNumber(f float64) string {
	if f == float64(int64(f)) && f < 1e15 && f > -1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func typeName(v any) string {
	switch v.(type) {
	case nil:
		return "nil"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64:
		return "number"
	default:
		return "unknown"
	}
}
