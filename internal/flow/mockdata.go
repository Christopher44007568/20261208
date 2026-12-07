package flow

import (
	"fmt"
	"math/rand"
	"time"
)

// SeedMock 用固定种子生成可重复的边界测试数据：
// 零损耗、损耗等于产出（净产出为 0）、超大数量、零比例替代料、
// 无替代料节点、库存刚好耗尽等边界场景。
func SeedMock(s *Store, seed int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Materials = map[string]*Material{}
	s.Flows = map[string]*Flow{}
	s.Records = nil
	s.Calcs = map[string]*CalcResult{}
	s.seq = 0

	rng := rand.New(rand.NewSource(seed))

	mats := []Material{
		{ID: "MAT-ORE", Name: "原矿", Unit: "kg"},
		{ID: "MAT-ORE-B", Name: "替代矿B", Unit: "kg"},
		{ID: "MAT-ORE-C", Name: "替代矿C", Unit: "kg"},
		{ID: "MAT-POWDER", Name: "矿粉", Unit: "kg"},
		{ID: "MAT-POWDER-B", Name: "回收粉", Unit: "kg"},
		{ID: "MAT-INGOT", Name: "锭坯", Unit: "pcs"},
		{ID: "MAT-PART", Name: "成品件", Unit: "pcs"},
	}
	for i := range mats {
		m := mats[i]
		s.Materials[m.ID] = &m
	}

	mkNode := func(id, name, in string, inQty float64, out string, outQty, loss float64, alts ...Alternative) Node {
		return Node{
			ID: id, Name: name,
			InputID: in, InputQty: inQty,
			OutputID: out, OutputQty: outQty,
			LossQty: loss, Alternatives: alts, ActiveAlt: -1,
		}
	}

	// 流程一：覆盖边界场景
	f1 := &Flow{
		ID:   "FLOW-001",
		Name: "选矿-成型主线",
		StartStock: map[string]float64{
			"MAT-ORE": 1000, "MAT-ORE-B": 500, "MAT-ORE-C": 0,
			"MAT-POWDER-B": 120,
		},
	}
	f1.Versions = []*FlowVersion{{
		Version: 1, Reason: "seed", Source: "mock-seed",
		CreatedAt: time.Now(),
		Nodes: []Node{
			mkNode("N1", "破碎", "MAT-ORE", 400, "MAT-POWDER", 400, 0,
				Alternative{MaterialID: "MAT-ORE-B", Ratio: 1.2},
				Alternative{MaterialID: "MAT-ORE-C", Ratio: 0}),
			mkNode("N2", "筛分", "MAT-POWDER", 300, "MAT-POWDER", 100, 100,
				Alternative{MaterialID: "MAT-POWDER-B", Ratio: 0.8}),
			mkNode("N3", "压坯", "MAT-POWDER", 100, "MAT-INGOT", 20, 2),
			mkNode("N4", "精加工", "MAT-INGOT", 18, "MAT-PART", 1e6, 5),
		},
	}}
	f1.ActiveVersion = 1

	// 流程二：随机边界数据（同一种子可重复）
	f2 := &Flow{
		ID:   "FLOW-002",
		Name: "回收支线",
		StartStock: map[string]float64{
			"MAT-POWDER-B": 50, // 库存刚好够第一个节点
		},
	}
	nodes2 := []Node{
		mkNode("R1", "回收入料", "MAT-POWDER-B", 50, "MAT-POWDER", 45, 5,
			Alternative{MaterialID: "MAT-ORE-B", Ratio: 0.5}),
	}
	for i := 2; i <= 4; i++ {
		loss := float64(rng.Intn(10))
		out := float64(rng.Intn(40)) + loss
		nodes2 = append(nodes2, mkNode(
			fmt.Sprintf("R%d", i), fmt.Sprintf("再生工序%d", i),
			"MAT-POWDER", out, "MAT-POWDER", out, loss,
			Alternative{MaterialID: "MAT-POWDER-B", Ratio: 0.9},
		))
	}
	f2.Versions = []*FlowVersion{{
		Version: 1, Reason: "seed", Source: "mock-seed",
		CreatedAt: time.Now(), Nodes: nodes2,
	}}
	f2.ActiveVersion = 1

	s.Flows[f1.ID] = f1
	s.Flows[f2.ID] = f2

	// 预置已完成处理记录（不可删除）
	base := time.Now().Add(-48 * time.Hour)
	recs := []*Record{
		{FlowID: "FLOW-001", Version: 1, NodeID: "N1", NodeName: "破碎",
			InputID: "MAT-ORE", InputQty: 400, OutputID: "MAT-POWDER",
			OutputQty: 400, LossQty: 0, CompletedAt: base},
		{FlowID: "FLOW-001", Version: 1, NodeID: "N2", NodeName: "筛分",
			InputID: "MAT-POWDER", InputQty: 300, OutputID: "MAT-POWDER",
			OutputQty: 0, LossQty: 100, CompletedAt: base.Add(2 * time.Hour)},
		{FlowID: "FLOW-002", Version: 1, NodeID: "R1", NodeName: "回收入料",
			InputID: "MAT-POWDER-B", InputQty: 50, OutputID: "MAT-POWDER",
			OutputQty: 40, LossQty: 5, CompletedAt: base.Add(4 * time.Hour)},
	}
	for _, r := range recs {
		s.seq++
		r.ID = fmt.Sprintf("REC-%04d", s.seq)
		r.Status = "completed"
		r.Immutable = true
		s.Records = append(s.Records, r)
	}
}
