package table

import "errors"

var (
	ErrNotFound      = errors.New("record not found")
	ErrCycle         = errors.New("move would create a cycle")
	ErrBadParent     = errors.New("target parent does not exist")
	ErrRefBroken     = errors.New("reference would be broken")
	ErrTaskCancelled = errors.New("task was cancelled by the user")
	ErrEmptyUpdate   = errors.New("no rows selected for update")
	ErrSkipNoReason  = errors.New("skip reason is required")
)
