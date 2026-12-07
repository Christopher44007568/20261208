package domain

import "time"

// RelationType 描述证据与审计发现之间的关系类型。
type RelationType string

const (
	// RelationSupport 支持：证据支撑该发现。
	RelationSupport RelationType = "support"
	// RelationRefute 反驳：证据反驳该发现。
	RelationRefute RelationType = "refute"
	// RelationPending 待核实：关系尚未核实。
	RelationPending RelationType = "pending"
	// RelationInvalid 已失效：证据删除或版本变化导致关系失效。
	RelationInvalid RelationType = "invalid"
)

// FindingStatus 审计发现/结论的复核状态。
type FindingStatus string

const (
	FindingInReview FindingStatus = "in_review" // 待复核
	FindingPassed   FindingStatus = "passed"    // 已通过（人工确认）
	FindingRejected FindingStatus = "rejected"  // 已驳回
)

// EvidenceStatus 证据生命周期状态。
type EvidenceStatus string

const (
	EvidenceActive   EvidenceStatus = "active"   // 有效
	EvidenceDeleted  EvidenceStatus = "deleted"  // 已删除，进入待复核
	EvidenceArchived EvidenceStatus = "archived" // 已归档
)

// Finding 审计发现（结论）。
type Finding struct {
	ID          string        `json:"id"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Status      FindingStatus `json:"status"`
	// Stale 表示结论依赖的证据已更新，旧结论不能自动重新通过。
	Stale     bool      `json:"stale"`
	UpdatedAt time.Time `json:"updatedAt"`
	Revision  int       `json:"revision"`
}

// EvidenceVersion 证据的一个不可变版本。
type EvidenceVersion struct {
	Version   int       `json:"version"`
	Content   string    `json:"content"`
	Source    string    `json:"source"`
	Hash      string    `json:"hash"`
	TestRunID string    `json:"testRunId,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Evidence 审计证据，包含有序版本链。
type Evidence struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Status         EvidenceStatus    `json:"status"`
	CurrentVersion int               `json:"currentVersion"`
	Versions       []EvidenceVersion `json:"versions"`
	DeletedAt      *time.Time        `json:"deletedAt,omitempty"`
	CreatedAt      time.Time         `json:"createdAt"`
}

// Relation 审计发现与证据版本之间的关系。
type Relation struct {
	ID            string       `json:"id"`
	FindingID     string       `json:"findingId"`
	EvidenceID    string       `json:"evidenceId"`
	EvidenceVer   int          `json:"evidenceVersion"`
	Type          RelationType `json:"type"`
	Note          string       `json:"note"`
	SourceEntry   string       `json:"sourceEntry"`
	ConflictBasis string       `json:"conflictBasis,omitempty"`
	Active        bool         `json:"active"`
	CreatedAt     time.Time    `json:"createdAt"`
	UpdatedAt     time.Time    `json:"updatedAt"`
}

// ChangeLog 记录每次关系修改及跨入口冲突依据。
type ChangeLog struct {
	ID            string    `json:"id"`
	RelationID    string    `json:"relationId"`
	FindingID     string    `json:"findingId"`
	EvidenceID    string    `json:"evidenceId"`
	Action        string    `json:"action"`
	FromType      string    `json:"fromType,omitempty"`
	ToType        string    `json:"toType,omitempty"`
	Entry         string    `json:"entry"`
	ConflictBasis string    `json:"conflictBasis,omitempty"`
	TestRunID     string    `json:"testRunId,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

// ReviewItem 待复核队列项：证据删除或版本更新后产生。
type ReviewItem struct {
	ID         string    `json:"id"`
	Reason     string    `json:"reason"`
	FindingID  string    `json:"findingId"`
	EvidenceID string    `json:"evidenceId"`
	RelationID string    `json:"relationId"`
	Resolved   bool      `json:"resolved"`
	CreatedAt  time.Time `json:"createdAt"`
}
