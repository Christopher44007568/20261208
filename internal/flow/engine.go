package flow

import "sort"

// NodeResult 单个节点的库存计算结果
type NodeResult struct {
	NodeID     string  `json:"nodeId"`
	InputID    string  `json:"inputId"`
	InputQty   float64 `json:"inputQty"`
	OutputID   string  `json:"outputId"`
	OutputQty  float64 `json:"outputQty"`
	LossQty    float64 `json:"lossQty"`
	StockAfter float64 `json:"stockAfter"` // 产出料库存（节点处理后）
	Shortage   bool    `json:"shortage"`   // 输入料不足
	Affected   bool    `json:"affected"`   // 本次重算是否受影响
}

// CalcResult 库存重算结果
type CalcResult struct {
	FlowID      string             `json:"flowId"`
	Version     int                `json:"version"`
	FromIndex   int                `json:"fromIndex"`
	Inventory   map[string]float64 `json:"inventory"`
	Nodes       []NodeResult       `json:"nodes"`
	AffectedIDs []string           `json:"affectedNodeIds"`
}

// Recalculate 从 fromIndex 开始重算库存与产出；fromIndex 之前的节点结果保持不变。
// prev 为上一次计算结果（可为 nil，表示全量重算）。
func Recalculate(f *Flow, fromIndex int, prev *CalcResult) *CalcResult {
	v := f.Active()
	if v == nil {
		return &CalcResult{FlowID: f.ID, Version: f.ActiveVersion}
	}
	if fromIndex < 0 {
		fromIndex = 0
	}
	if fromIndex > len(v.Nodes) {
		fromIndex = len(v.Nodes)
	}

	inv := map[string]float64{}
	for k, val := range f.StartStock {
		inv[k] = val
	}
	nodes := make([]NodeResult, 0, len(v.Nodes))

	// 重放 fromIndex 之前的节点，保持其结果不变
	for i := 0; i < fromIndex && i < len(v.Nodes); i++ {
		var nr NodeResult
		if prev != nil && i < len(prev.Nodes) && prev.Nodes[i].NodeID == v.Nodes[i].ID {
			nr = prev.Nodes[i]
			nr.Affected = false // 复用结果不属于本次重算范围
		} else {
			nr = applyNode(&v.Nodes[i], inv)
		}
		// 无论复用还是重放，都要把库存推进到该节点之后的状态
		inv = replayInventory(&v.Nodes[i], inv)
		nodes = append(nodes, nr)
	}

	// 只重算受影响部分
	affected := []string{}
	for i := fromIndex; i < len(v.Nodes); i++ {
		nr := applyNode(&v.Nodes[i], inv)
		nr.Affected = true
		affected = append(affected, nr.NodeID)
		nodes = append(nodes, nr)
	}

	return &CalcResult{
		FlowID:      f.ID,
		Version:     v.Version,
		FromIndex:   fromIndex,
		Inventory:   inv,
		Nodes:       nodes,
		AffectedIDs: affected,
	}
}

// applyNode 计算单个节点并推进库存
func applyNode(n *Node, inv map[string]float64) NodeResult {
	inID, inQty := n.EffectiveInput()
	nr := NodeResult{
		NodeID:   n.ID,
		InputID:  inID,
		InputQty: inQty,
		OutputID: n.OutputID,
		LossQty:  n.LossQty,
	}
	if inv[inID] < inQty {
		nr.Shortage = true
	}
	inv[inID] -= inQty
	net := n.OutputQty - n.LossQty
	if net < 0 {
		net = 0
	}
	nr.OutputQty = net
	inv[n.OutputID] += net
	nr.StockAfter = inv[n.OutputID]
	return nr
}

// replayInventory 只推进库存，不产生新结果
func replayInventory(n *Node, inv map[string]float64) map[string]float64 {
	inID, inQty := n.EffectiveInput()
	inv[inID] -= inQty
	net := n.OutputQty - n.LossQty
	if net < 0 {
		net = 0
	}
	inv[n.OutputID] += net
	return inv
}

// SortedInventory 排序后的库存条目，便于前端稳定渲染
type InventoryEntry struct {
	MaterialID string  `json:"materialId"`
	Qty        float64 `json:"qty"`
}

func SortedInventory(inv map[string]float64) []InventoryEntry {
	out := make([]InventoryEntry, 0, len(inv))
	for k, v := range inv {
		out = append(out, InventoryEntry{MaterialID: k, Qty: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].MaterialID < out[j].MaterialID })
	return out
}
