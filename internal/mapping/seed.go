package mapping

// SeedTree is a three-level header. Leaf IDs are stable identities: dragging
// groups changes display order but never changes these IDs.
func SeedTree() []HeaderNode {
	return []HeaderNode{
		{
			ID: "g_customer", Label: "客户信息",
			Children: []HeaderNode{
				{ID: "l_name", Label: "客户名称", Leaf: &LeafMeta{SourceType: "string"}},
				{ID: "l_age", Label: "客户年龄", Leaf: &LeafMeta{SourceType: "number"}},
				{ID: "l_vip", Label: "是否VIP", Leaf: &LeafMeta{SourceType: "bool"}},
			},
		},
		{
			ID: "g_order", Label: "订单信息",
			Children: []HeaderNode{
				{ID: "l_orderno", Label: "订单编号", Leaf: &LeafMeta{SourceType: "string"}},
				{ID: "l_amount", Label: "订单金额", Leaf: &LeafMeta{SourceType: "number"}},
				{ID: "l_payday", Label: "支付日期", Leaf: &LeafMeta{SourceType: "date"}},
			},
		},
	}
}

// SeedTargets defines the destination schema.
func SeedTargets() []TargetField {
	return []TargetField{
		{ID: "t_customer_name", Label: "客户名称", Type: "string", Required: true},
		{ID: "t_customer_age", Label: "客户年龄", Type: "number", Required: false},
		{ID: "t_is_vip", Label: "VIP标记", Type: "bool", Required: false},
		{ID: "t_order_no", Label: "订单号", Type: "string", Required: true},
		{ID: "t_amount", Label: "金额", Type: "number", Required: true},
		{ID: "t_pay_date", Label: "支付日期", Type: "date", Required: false},
	}
}

// SeedBindings starts with one confirmed mapping set. It contains no
// conflict initially; tests/UI reproduce conflicts by rebinding leaves.
func SeedBindings() []Binding {
	return []Binding{
		{LeafID: "l_name", TargetID: "t_customer_name"},
		{LeafID: "l_age", TargetID: "t_customer_age"},
		{LeafID: "l_vip", TargetID: "t_is_vip"},
		{LeafID: "l_orderno", TargetID: "t_order_no"},
		{LeafID: "l_amount", TargetID: "t_amount"},
		{LeafID: "l_payday", TargetID: "t_pay_date"},
	}
}
