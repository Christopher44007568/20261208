package a11y

func mkNode(id, role, name, domID string, states []string, children ...*Node) *Node {
	n := &Node{
		ID:       id,
		Role:     role,
		Name:     name,
		States:   states,
		DOMID:    domID,
		Children: children,
	}
	if domID != "" {
		n.DOMSelector = "#" + domID
		n.DOMPath = "body > " + n.DOMSelector
	}
	if n.States == nil {
		n.States = []string{}
	}
	return n
}

func states(values ...string) []string {
	return values
}

func orderCase() SampleCase {
	beforeShipping := mkNode("region-shipping", "region", "收货信息", "shipping-card", nil,
		mkNode("input-recipient", "textbox", "收货人", "recipient-input", states("required", "valid")),
		mkNode("input-phone", "textbox", "手机号", "phone-input", states("required", "valid")),
		mkNode("btn-edit-address", "button", "编辑收货地址", "edit-address", states("focusable")),
	)

	beforeItems := mkNode("region-items", "region", "商品明细", "items-card", nil,
		mkNode("table-products", "table", "商品列表", "products-table", nil,
			mkNode("row-item-1", "row", "商品行 1", "cart-item-1", states("expanded"),
				mkNode("cell-name-1", "cell", "无线降噪耳机", "", nil),
				mkNode("cell-qty-1", "cell", "数量 1", "", nil),
				mkNode("btn-remove-1", "button", "移除", "remove-item-1", states("focusable")),
			),
			mkNode("row-item-2", "row", "商品行 2", "cart-item-2", nil,
				mkNode("cell-name-2", "cell", "USB-C 充电线", "", nil),
				mkNode("cell-qty-2", "cell", "数量 2", "", nil),
				mkNode("btn-remove-2", "button", "移除", "remove-item-2", states("focusable")),
			),
		),
		mkNode("btn-track", "button", "查看物流", "track-order", states("focusable")),
		mkNode("status-delivery", "text", "预计 8 月 3 日送达", "delivery-status", nil),
	)

	beforeHelp := mkNode("complementary-help", "complementary", "帮助中心", "help-panel", nil,
		mkNode("link-returns", "link", "退换货政策", "returns-link", states("focusable")),
		mkNode("link-contact", "link", "联系客服", "contact-link", states("focusable")),
		mkNode("text-delivery-note", "text", "配送说明", "delivery-note", nil),
	)

	before := mkNode("doc-order", "document", "订单详情 · SO-20260801", "order-page", nil,
		mkNode("main-order", "main", "订单内容", "order-main", nil,
			mkNode("heading-order", "heading", "订单 SO-20260801", "order-title", nil),
			mkNode("group-summary", "group", "订单摘要", "summary-block", nil,
				mkNode("summary-state", "text", "状态：待收货", "summary-status", nil),
				mkNode("summary-total", "text", "实付 ¥1,298.00", "summary-total", nil),
			),
			beforeShipping,
			beforeItems,
			mkNode("btn-confirm", "button", "确认收货", "confirm-receipt", states("focusable")),
		),
		beforeHelp,
	)

	afterShipping := mkNode("region-shipping", "region", "收货信息", "shipping-card", nil,
		mkNode("input-recipient", "textbox", "收货人", "recipient-input", states("required", "invalid")),
		mkNode("input-phone", "textbox", "手机号", "phone-input", states("required", "valid")),
		mkNode("input-address", "textbox", "详细地址", "address-input", states("required", "valid")),
		mkNode("btn-edit-address", "button", "编辑收货地址", "edit-address", states("focusable")),
	)

	afterItems := mkNode("region-items", "region", "商品明细", "items-card", nil,
		mkNode("table-products", "table", "商品列表", "products-table", nil,
			mkNode("row-item-1", "row", "商品行 1", "cart-item-1", states("expanded", "selected"),
				mkNode("cell-name-1", "cell", "无线降噪耳机", "", nil),
				mkNode("cell-qty-1", "cell", "数量 1", "", nil),
				mkNode("btn-remove-1", "button", "移除", "remove-item-1", states("focusable")),
			),
			mkNode("row-item-2", "row", "商品行 2", "cart-item-2", nil,
				mkNode("cell-name-2", "cell", "USB-C 充电线", "", nil),
				mkNode("cell-qty-2", "cell", "数量 2", "", nil),
				mkNode("btn-remove-2", "button", "移除", "remove-item-2", states("focusable")),
			),
		),
		mkNode("btn-track", "button", "查看物流", "track-order", states("focusable")),
		mkNode("btn-track-secondary", "button", "查看物流", "track-order-secondary", states("focusable", "disabled")),
		mkNode("status-delivery", "status", "预计 8 月 3 日送达", "delivery-status", nil),
	)

	after := mkNode("doc-order", "document", "订单详情 · SO-20260801", "order-page", nil,
		mkNode("main-order", "main", "订单内容", "order-main", nil,
			mkNode("heading-order", "heading", "订单详情 SO-20260801", "order-title", nil),
			mkNode("group-summary", "group", "订单摘要", "summary-block", nil,
				mkNode("summary-state", "status", "状态：已完成", "summary-status", nil),
				mkNode("summary-total", "text", "实付 ¥1,298.00", "summary-total", nil),
			),
			afterShipping,
			afterItems,
			mkNode("btn-confirm", "button", "确认收货", "confirm-receipt", states("focusable", "disabled")),
			mkNode("link-contact", "link", "联系客服", "contact-link", states("focusable")),
		),
		mkNode("complementary-help", "complementary", "帮助中心", "help-panel", nil,
			mkNode("link-returns", "link", "退换货政策", "returns-link", states("focusable")),
			mkNode("link-invoice", "link", "开具发票", "invoice-link", states("focusable")),
		),
	)

	return SampleCase{
		Meta: CaseMeta{
			BusinessNo:  "WO-2026-0801",
			CaseName:    "订单详情页",
			Route:       "/orders/SO-20260801",
			ReleaseFrom: "v2.17.0",
			ReleaseTo:   "v2.18.0",
			CapturedAt:  "2026-08-01T09:42:18+08:00",
		},
		Before: before,
		After:  after,
	}
}
