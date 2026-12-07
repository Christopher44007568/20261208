package service

import "errors"

var (
	ErrNotFound        = errors.New("资源不存在")
	ErrDeleted         = errors.New("证据已删除，需先恢复或进入待复核")
	ErrConflictBasis   = errors.New("跨入口修改必须提供冲突依据")
	ErrStaleConclusion = errors.New("旧结论已失效，不能自动重新通过，需人工复核")
	ErrCannotApprove   = errors.New("当前证据关系不满足通过条件（仍有反驳或待核实关系）")
	ErrInvalidVersion  = errors.New("对比版本不存在")
	ErrInvalidType     = errors.New("不支持的关系类型")
)

// ConflictError 携带冲突明细，便于 HTTP 层返回 409。
type ConflictError struct {
	Op    string
	Entry string
}

func (e *ConflictError) Error() string {
	return "入口 " + e.Entry + " 的修改与其他入口冲突：" + e.Op
}
