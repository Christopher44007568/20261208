package engine

import "fmt"

// Error is a template diagnostic located to a source line and, when available,
// the offending expression.
type Error struct {
	Line   int    `json:"line"`
	Col    int    `json:"col"`
	Expr   string `json:"expr"`
	Reason string `json:"reason"`
	Kind   string `json:"kind"`
}

func (e *Error) Error() string {
	if e.Expr != "" {
		return fmt.Sprintf("line %d col %d: %s (expression: %q)", e.Line, e.Col, e.Reason, e.Expr)
	}
	return fmt.Sprintf("line %d col %d: %s", e.Line, e.Col, e.Reason)
}

func syntaxError(line, col int, expr, reason string) *Error {
	return &Error{Line: line, Col: col, Expr: expr, Reason: reason, Kind: "syntax"}
}

func runtimeError(line, col int, expr, reason string) *Error {
	return &Error{Line: line, Col: col, Expr: expr, Reason: reason, Kind: "runtime"}
}

// LoopBudgetError reports that the iteration budget was exhausted. Rendering
// stops cleanly and the partial output is still returned (editor stays usable).
type LoopBudgetError struct {
	Iterations int `json:"iterations"`
	Budget     int `json:"budget"`
}

func (e *LoopBudgetError) Error() string {
	return fmt.Sprintf("loop budget exhausted: %d iterations reached limit %d", e.Iterations, e.Budget)
}
