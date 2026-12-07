package mapping

import "errors"

// Sentinel errors surfaced with Chinese reasons by the API layer.
var (
	// ErrConflicts means batch apply was blocked by unresolved conflicts.
	ErrConflicts = errors.New("存在未解决的映射冲突，已阻止批量应用")
	// ErrNothingToUndo means no snapshot is available.
	ErrNothingToUndo = errors.New("没有可撤销的映射操作")
)
