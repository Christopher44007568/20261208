package engine

// SampleGraph returns the deterministic demo rule graph used by the Go
// interface stub. The same graph and variables always produce the same
// trace, so the visual debugger can re-check results repeatedly.
func SampleGraph(version int) *Graph {
	return &Graph{
		ID:          "order-discount",
		Name:        "订单折扣规则图",
		Version:     version,
		Description: "根据订单金额与会员等级计算折扣，用于可视化规则调试样例",
		Nodes: []Node{
			{
				ID:          "n_start",
				Kind:        KindStart,
				Label:       "接收订单",
				Description: "规则图入口，读取订单变量",
			},
			{
				ID:          "n_high_amount",
				Kind:        KindCondition,
				Label:       "大额订单判断",
				Condition:   "amount >= 1000",
				Description: "判断订单金额是否达到大额门槛",
			},
			{
				ID:          "n_vip",
				Kind:        KindCondition,
				Label:       "会员判断",
				Condition:   "vip == true",
				Description: "判断下单用户是否为会员",
			},
			{
				ID:          "n_mid_amount",
				Kind:        KindCondition,
				Label:       "中额订单判断",
				Condition:   "amount >= 500",
				Description: "判断订单金额是否达到中额门槛",
			},
			{
				ID:          "n_result_vip_high",
				Kind:        KindResult,
				Label:       "会员大额折扣",
				ResultValue: "amount * 0.2",
				Description: "会员且大额订单，减免 20%",
			},
			{
				ID:          "n_result_high",
				Kind:        KindResult,
				Label:       "普通大额折扣",
				ResultValue: "amount * 0.1",
				Description: "非会员大额订单，减免 10%",
			},
			{
				ID:          "n_result_mid",
				Kind:        KindResult,
				Label:       "中额折扣",
				ResultValue: "amount * 0.05",
				Description: "中额订单，减免 5%",
			},
			{
				ID:          "n_result_none",
				Kind:        KindResult,
				Label:       "无折扣",
				ResultValue: "0",
				Description: "不满足任何优惠条件",
			},
		},
		Edges: []Edge{
			{From: "n_start", To: "n_high_amount"},
			{From: "n_high_amount", To: "n_vip", Take: "true"},
			{From: "n_high_amount", To: "n_mid_amount", Take: "false"},
			{From: "n_vip", To: "n_result_vip_high", Take: "true"},
			{From: "n_vip", To: "n_result_high", Take: "false"},
			{From: "n_mid_amount", To: "n_result_mid", Take: "true"},
			{From: "n_mid_amount", To: "n_result_none", Take: "false"},
		},
		Vars: map[string]any{
			"amount": 1200.0,
			"vip":    true,
		},
	}
}

// SampleVariables returns the default variable snapshot bundled with the
// sample graph. A fresh map is returned each call so callers cannot mutate
// the original data.
func SampleVariables() map[string]any {
	return map[string]any{
		"amount": 1200.0,
		"vip":    true,
	}
}
