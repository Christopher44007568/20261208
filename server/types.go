package server

import "time"

// FieldState 是单字段的版本化状态。每次成功应用建议或人工修改都会产生新版本，
// 并把旧值压入 History，供“回退到上一建议”使用。
type FieldState struct {
	Value     string   `json:"value"`
	Version   int      `json:"version"`
	UpdatedBy string   `json:"updatedBy"` // suggestion:<id> | manual | rollback
	History   []string `json:"history"`   // 历史值，索引 0 为最早的原值
}

// Anomaly 标记一条记录上的异常，建议与 (recordId, field, fieldVersion) 绑定。
type Anomaly struct {
	ID             string      `json:"id"`
	RecordID       string      `json:"recordId"`
	Field          string      `json:"field"`
	AnomalyType    string      `json:"anomalyType"`
	Message        string      `json:"message"`
	Status         string      `json:"status"` // open | repaired | failed | cancelled
	FailureReason  string      `json:"failureReason,omitempty"`
	Suggestion     *Suggestion `json:"suggestion,omitempty"`
	BindingVersion int         `json:"bindingVersion"` // 生成建议时的字段版本
	UpdatedAt      time.Time   `json:"updatedAt"`
}

// Suggestion 是修复建议，绑定记录与字段版本；字段版本变化后 Stale=true。
type Suggestion struct {
	ID             string    `json:"id"`
	RecordID       string    `json:"recordId"`
	Field          string    `json:"field"`
	FieldVersion   int       `json:"fieldVersion"`
	RuleID         string    `json:"ruleId"`
	OriginalValue  string    `json:"originalValue"`
	SuggestedValue string    `json:"suggestedValue"`
	Reason         string    `json:"reason"`
	Stale          bool      `json:"stale"` // 字段版本已变化，建议过期需重新获取
	Applied        bool      `json:"applied"`
	AppliedAt      time.Time `json:"appliedAt,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

// Evidence 是持久化的修复依据，刷新后仍可查看，筛选变化也不会清除。
type Evidence struct {
	ID        string    `json:"id"`
	RecordID  string    `json:"recordID"`
	Field     string    `json:"field"`
	RuleID    string    `json:"ruleId"`
	Action    string    `json:"action"` // suggested | applied | manual | rollback | failed | cancelled
	FromValue string    `json:"fromValue"`
	ToValue   string    `json:"toValue"`
	Reason    string    `json:"reason"`
	At        time.Time `json:"at"`
}

type Record struct {
	ID        string                `json:"id"`
	Name      string                `json:"name"`
	Fields    map[string]FieldState `json:"fields"`
	Anomalies []Anomaly             `json:"anomalies"`
	SubmitOK  bool                  `json:"submitOk"`
}

// Scenario 是一个可切换的本地联调场景，各自独立持久化。
type Scenario struct {
	Key      string     `json:"key"`
	Title    string     `json:"title"`
	Columns  []string   `json:"columns"`
	Records  []*Record  `json:"records"`
	Evidence []Evidence `json:"evidence"`
	SavedAt  time.Time  `json:"savedAt"`
}

// FaultConfig 控制本地联调的故障注入。
type FaultConfig struct {
	TimeoutFirstSuggestion bool     `json:"timeoutFirstSuggestion"`
	TimeoutPending         []string `json:"timeoutPending"` // 下一次 suggestion 调用要超时的 anomalyId
	FailApplyAnomalyIDs    []string `json:"failApplyAnomalyIds"`
	FailCommitRecordIDs    []string `json:"failCommitRecordIds"`
	timedOut               map[string]bool
}

type APIError struct {
	Message string `json:"error"`
	Code    string `json:"code"`
}

func (e *APIError) Error() string {
	return e.Message
}
