package intent

import "fmt"

// Stable error codes shared with the HTTP/JSON layer and the frontend.
const (
	CodeBadRequest      = "BAD_REQUEST"
	CodeNotFound        = "NOT_FOUND"
	CodeVersionConflict = "VERSION_CONFLICT"
	CodeSourceChanged   = "SOURCE_CHANGED"
	CodeInvalidState    = "INVALID_STATE"
	CodeGrantInvalid    = "GRANT_INVALIDATED"
	CodeUpstreamFailure = "MOCK_UPSTREAM_ERROR"
	CodeTempUnavailable = "TEMP_ADDRESS_UNAVAILABLE"
	CodeTaskNotFound    = "TASK_NOT_FOUND"
)

// AppError is the canonical error returned by the confirmer core. Every error
// carries a human-readable Chinese reason so callers never receive a bare
// status code.
type AppError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Reason  string         `json:"reason"`
	Status  int            `json:"-"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *AppError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("%s: %s (%s)", e.Code, e.Message, e.Reason)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func NewError(code, message, reason string, status int) *AppError {
	return &AppError{Code: code, Message: message, Reason: reason, Status: status}
}

// WithDetails attaches structured details and returns the error for chaining.
func (e *AppError) WithDetails(details map[string]any) *AppError {
	e.Details = details
	return e
}

// RevisionConflict is raised when a confirm/resume carries a revision that is
// not the current one. The core never chooses between versions on the
// caller's behalf: both revisions and their attribute fingerprints are
// reported so the UI can ask the user to pick explicitly.
type RevisionConflict struct {
	YourRevision       int64     `json:"yourRevision"`
	CurrentRevision    int64     `json:"currentRevision"`
	YourFingerprint    string    `json:"yourFingerprint"`
	CurrentFingerprint string    `json:"currentFingerprint"`
	CurrentSnapshot    *Snapshot `json:"currentSnapshot"`
	Message            string    `json:"message"`
}

func (e *RevisionConflict) Error() string {
	return fmt.Sprintf("intent revision conflict: client v%d vs current v%d",
		e.YourRevision, e.CurrentRevision)
}

// AsAppError converts a RevisionConflict into the HTTP-facing error shape.
func (e *RevisionConflict) AsAppError() *AppError {
	return NewError(
		CodeVersionConflict,
		"下载意图的来源版本已变化，不能悄悄选择其中一个版本",
		fmt.Sprintf("你打开的是 v%d，服务端当前为 v%d；请查看两个版本的差异后显式选择",
			e.YourRevision, e.CurrentRevision),
		409,
	).WithDetails(map[string]any{
		"yourRevision":           e.YourRevision,
		"currentRevision":        e.CurrentRevision,
		"yourFingerprint":        e.YourFingerprint,
		"currentFingerprint":     e.CurrentFingerprint,
		"currentSnapshot":        e.CurrentSnapshot,
		"requiresExplicitChoice": true,
	})
}
