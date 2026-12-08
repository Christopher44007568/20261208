package a11y

type SampleCase struct {
	Meta   CaseMeta
	Before *Node
	After  *Node
}

func cloneTree(n *Node) *Node {
	if n == nil {
		return nil
	}
	c := *n
	c.States = append([]string{}, n.States...)
	c.Children = make([]*Node, 0, len(n.Children))
	for _, child := range n.Children {
		c.Children = append(c.Children, cloneTree(child))
	}
	return &c
}

func checkoutCase() SampleCase {
	before := mkNode("doc-checkout", "document", "结算 · SO-20260803", "checkout-page", nil,
		mkNode("main-checkout", "main", "结算流程", "checkout-main", nil,
			mkNode("heading-checkout", "heading", "确认你的订单", "checkout-title", nil),
			mkNode("group-address", "group", "收货地址", "address-group", nil,
				mkNode("radio-address-a", "radio", "李雷 · 望京", "address-a", states("checked")),
				mkNode("radio-address-b", "radio", "韩梅梅 · 国贸", "address-b", nil),
				mkNode("btn-new-address", "button", "新增地址", "new-address", states("focusable")),
			),
			mkNode("group-payment", "group", "优惠与支付", "payment-group", nil,
				mkNode("input-coupon", "textbox", "优惠码", "coupon-input", states("required", "valid")),
				mkNode("btn-coupon-a", "button", "使用优惠券", "coupon-a", states("focusable")),
				mkNode("btn-coupon-b", "button", "使用优惠券", "coupon-b", states("focusable")),
				mkNode("link-coupon-help", "link", "查看可用优惠", "coupon-help", states("focusable")),
			),
			mkNode("btn-pay", "button", "立即支付", "pay-button", states("focusable", "disabled")),
			mkNode("link-back", "link", "返回购物车", "back-to-cart", states("focusable")),
		),
		mkNode("complementary-summary", "complementary", "订单摘要", "checkout-summary", nil,
			mkNode("text-total", "text", "应付 ¥3,482.00", "order-total", nil),
			mkNode("text-shipping", "text", "含运费 ¥0.00", "shipping-cost", nil),
		),
	)

	after := mkNode("doc-checkout", "document", "结算 · SO-20260803", "checkout-page", nil,
		mkNode("main-checkout", "main", "结算流程", "checkout-main", nil,
			mkNode("heading-checkout", "heading", "确认订单信息", "checkout-title", nil),
			mkNode("group-address", "group", "收货地址", "address-group", nil,
				mkNode("radio-address-a", "radio", "李雷 · 望京", "address-a", states("checked", "selected")),
				mkNode("radio-address-b", "radio", "韩梅梅 · 国贸", "address-b", nil),
				mkNode("btn-new-address", "button", "新增地址", "new-address", states("focusable")),
			),
			mkNode("group-payment", "group", "优惠与支付", "payment-group", nil,
				mkNode("input-coupon", "textbox", "优惠码（选填）", "coupon-input", states("required", "invalid")),
				mkNode("btn-coupon-a", "button", "使用优惠券", "coupon-a", states("focusable")),
				mkNode("btn-coupon-b", "button", "使用优惠券", "coupon-b", states("focusable", "disabled")),
				mkNode("btn-coupon-help", "button", "查看可用优惠", "coupon-help", states("focusable")),
			),
			mkNode("btn-pay", "button", "立即支付", "pay-button", states("focusable")),
			mkNode("link-back", "link", "返回购物车", "back-to-cart", states("focusable")),
		),
		mkNode("complementary-summary", "complementary", "订单摘要", "checkout-summary", nil,
			mkNode("text-total", "text", "应付 ¥3,282.00", "order-total", nil),
			mkNode("text-shipping", "text", "含运费 ¥0.00", "shipping-cost", nil),
		),
	)

	return SampleCase{
		Meta: CaseMeta{
			BusinessNo:  "WO-2026-0802",
			CaseName:    "结算确认页",
			Route:       "/checkout/SO-20260803",
			ReleaseFrom: "v2.17.0",
			ReleaseTo:   "v2.18.0",
			CapturedAt:  "2026-08-01T14:06:32+08:00",
		},
		Before: before,
		After:  after,
	}
}

func accountCase() SampleCase {
	before := mkNode("doc-account", "document", "账户设置 · 个人中心", "account-page", nil,
		mkNode("main-account", "main", "账户设置", "account-main", nil,
			mkNode("heading-account", "heading", "个人资料", "account-title", nil),
			mkNode("group-profile", "group", "基本资料", "profile-group", nil,
				mkNode("input-nickname", "textbox", "昵称", "nickname-input", states("required", "valid")),
				mkNode("input-email", "textbox", "邮箱", "email-input", states("required", "valid")),
				mkNode("btn-save", "button", "保存更改", "save-profile", states("focusable")),
			),
			mkNode("group-security", "group", "安全设置", "security-group", nil,
				mkNode("link-password", "link", "修改密码", "change-password", states("focusable")),
				mkNode("link-sessions", "link", "登录设备", "login-sessions", states("focusable")),
			),
		),
	)

	return SampleCase{
		Meta: CaseMeta{
			BusinessNo:  "WO-2026-0803",
			CaseName:    "账户设置页",
			Route:       "/account/profile",
			ReleaseFrom: "v2.17.0",
			ReleaseTo:   "v2.18.0",
			CapturedAt:  "2026-08-01T16:20:10+08:00",
		},
		Before: before,
		After:  cloneTree(before),
	}
}

func sampleCases() []SampleCase {
	return []SampleCase{orderCase(), checkoutCase(), accountCase()}
}
