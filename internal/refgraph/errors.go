package refgraph

import (
	"errors"
	"fmt"
)

// ErrorCode classifies a structured graph update failure so the HTTP layer
// can map it to a stable status code and the UI can show the reason.
type ErrorCode string

const (
	// ErrInvalidInput means a request field is missing or malformed.
	ErrInvalidInput ErrorCode = "invalid_input"
	// ErrNotFound means a business number does not match any record.
	ErrNotFound ErrorCode = "not_found"
	// ErrConflict means the operation cannot be applied to the current graph.
	ErrConflict ErrorCode = "conflict"
	// ErrRepository means the storage seam failed while committing a step.
	ErrRepository ErrorCode = "repository"
)

// ReasonError carries a human-readable Chinese reason for every rejected
// structured reference-graph update. The Reason is always safe to display.
type ReasonError struct {
	Code   ErrorCode `json:"code"`
	Reason string    `json:"error"`
}

func (e *ReasonError) Error() string {
	if e == nil {
		return ""
	}
	return e.Reason
}

// NewReason builds a ReasonError with a formatted reason.
func NewReason(code ErrorCode, format string, args ...any) *ReasonError {
	return &ReasonError{Code: code, Reason: fmt.Sprintf(format, args...)}
}

// AsReason reports whether err is a *ReasonError and returns it.
func AsReason(err error) (*ReasonError, bool) {
	if err == nil {
		return nil, false
	}
	var reason *ReasonError
	if errors.As(err, &reason) {
		return reason, true
	}
	return nil, false
}
