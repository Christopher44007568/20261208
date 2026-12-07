package flow

import "time"

// Material 物料
type Material struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Unit string `json:"unit"`
}

// Alternative 可替代料：Ratio 为替代 1 单位主输入料所需的替代料数量
type Alternative struct {
	MaterialID string  `json:"materialId"`
	Ratio      float64 `json:"ratio"`
}

// Node 处理节点：记录输入、产出、损耗与可替代料
type Node struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	InputID      string        `json:"inputId"`
	InputQty     float64       `json:"inputQty"`
	OutputID     string        `json:"outputId"`
	OutputQty    float64       `json:"outputQty"`
	LossQty      float64       `json:"lossQty"`
	Alternatives []Alternative `json:"alternatives"`
	ActiveAlt    int           `json:"activeAlt"` // -1 表示使用主输入料
}

// EffectiveInput 返回当前生效的输入料与数量
func (n *Node) EffectiveInput() (string, float64) {
	if n.ActiveAlt >= 0 && n.ActiveAlt < len(n.Alternatives) {
		alt := n.Alternatives[n.ActiveAlt]
		return alt.MaterialID, n.InputQty * alt.Ratio
	}
	return n.InputID, n.InputQty
}

// FlowVersion 流程版本：节点快照 + 来源/失败节点元数据
type FlowVersion struct {
	Version    int       `json:"version"`
	Reason     string    `json:"reason"` // seed / substitute / rollback
	Source     string    `json:"source"` // 来源
	FailedNode string    `json:"failedNode"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"createdAt"`
	Nodes      []Node    `json:"nodes"`
}

// Flow 物料处理流程
type Flow struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	StartStock    map[string]float64 `json:"startStock"`
	Versions      []*FlowVersion     `json:"versions"`
	ActiveVersion int                `json:"activeVersion"`
}

// Active 返回当前生效版本
func (f *Flow) Active() *FlowVersion {
	for _, v := range f.Versions {
		if v.Version == f.ActiveVersion {
			return v
		}
	}
	return nil
}

// Record 已完成处理记录：不可删除、不可修改
type Record struct {
	ID          string    `json:"id"`
	FlowID      string    `json:"flowId"`
	Version     int       `json:"version"`
	NodeID      string    `json:"nodeId"`
	NodeName    string    `json:"nodeName"`
	InputID     string    `json:"inputId"`
	InputQty    float64   `json:"inputQty"`
	OutputID    string    `json:"outputId"`
	OutputQty   float64   `json:"outputQty"`
	LossQty     float64   `json:"lossQty"`
	Status      string    `json:"status"` // completed
	CompletedAt time.Time `json:"completedAt"`
	Immutable   bool      `json:"immutable"`
}

// BranchProcessRequest 处理物料流程分支请求：来源、版本、失败节点缺一不可
type BranchProcessRequest struct {
	Source     string `json:"source"`
	Version    int    `json:"version"`
	FailedNode string `json:"failedNode"`
	Action     string `json:"action"` // retry / skip / substitute
}

// Validate 校验必填字段，返回缺失字段列表
func (r *BranchProcessRequest) Validate() []string {
	var missing []string
	if r.Source == "" {
		missing = append(missing, "source")
	}
	if r.Version <= 0 {
		missing = append(missing, "version")
	}
	if r.FailedNode == "" {
		missing = append(missing, "failedNode")
	}
	return missing
}
