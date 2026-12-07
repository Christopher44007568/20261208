package server

import "time"

func field(value string) FieldState {
	return FieldState{Value: value, Version: 1, UpdatedBy: "seed", History: []string{value}}
}

func openAnomaly(id, recordID, fieldName, typ, message string) Anomaly {
	return Anomaly{
		ID: id, RecordID: recordID, Field: fieldName,
		AnomalyType: typ, Message: message,
		Status: "open", UpdatedAt: time.Now(),
	}
}

// SeedScenarios 返回本地联调用的两个场景，场景之间数据与修复依据完全隔离。
func SeedScenarios() map[string]*Scenario {
	orders := &Scenario{
		Key:     "orders",
		Title:   "订单数据场景",
		Columns: []string{"orderNo", "customer", "amount", "email"},
		Records: []*Record{
			{
				ID:   "o-1001",
				Name: "订单 1001",
				Fields: map[string]FieldState{
					"orderNo":  field("ord-1001"),
					"customer": field("  北京 云图科技 "),
					"amount":   field("1,299.00"),
					"email":    field("contact@yuntu.example.com"),
				},
				Anomalies: []Anomaly{
					openAnomaly("a-o1-cust", "o-1001", "customer", "whitespace", "客户名称包含首尾多余空格"),
					openAnomaly("a-o1-amt", "o-1001", "amount", "non_numeric", "金额含千分位逗号，无法直接入库"),
				},
			},
			{
				ID:   "o-1002",
				Name: "订单 1002",
				Fields: map[string]FieldState{
					"orderNo":  field("ORD-1002"),
					"customer": field("上海瀚海贸易"),
					"amount":   field("88.5"),
					"email":    field("support#hanhai.example.com"),
				},
				Anomalies: []Anomaly{
					openAnomaly("a-o2-mail", "o-1002", "email", "invalid_email", "邮箱格式非法：缺少 @ 符号"),
					openAnomaly("a-o2-no", "o-1002", "orderNo", "case", "订单号大小写不统一"),
				},
			},
			{
				ID:   "o-1003",
				Name: "订单 1003",
				Fields: map[string]FieldState{
					"orderNo":  field("ord-1003"),
					"customer": field("广州新风零售"),
					"amount":   field("-50"),
					"email":    field("ops@xinfeng.example.com"),
				},
				Anomalies: []Anomaly{
					openAnomaly("a-o3-amt", "o-1003", "amount", "negative", "金额为负数，疑似符号错误"),
				},
			},
			{
				ID:   "o-1004",
				Name: "订单 1004",
				Fields: map[string]FieldState{
					"orderNo":  field("ord-1004"),
					"customer": field("杭州青禾网络"),
					"amount":   field("320.00"),
					"email":    field("he@qinghe.example.com"),
				},
			},
			{
				ID:   "o-1005",
				Name: "订单 1005",
				Fields: map[string]FieldState{
					"orderNo":  field("ord-1005"),
					"customer": field(" 深圳 星河电商  "),
					"amount":   field("2,050"),
					"email":    field("service@xinghe.example.com"),
				},
				Anomalies: []Anomaly{
					openAnomaly("a-o5-cust", "o-1005", "customer", "whitespace", "客户名称包含首尾多余空格"),
					openAnomaly("a-o5-amt", "o-1005", "amount", "non_numeric", "金额含千分位逗号，无法直接入库"),
				},
			},
		},
	}

	customers := &Scenario{
		Key:     "customers",
		Title:   "客户主数据场景",
		Columns: []string{"code", "fullName", "phone", "level"},
		Records: []*Record{
			{
				ID:   "c-2001",
				Name: "客户 2001",
				Fields: map[string]FieldState{
					"code":     field("CUST-2001"),
					"fullName": field("成都锦里商贸有限公司"),
					"phone":    field("138 0000 2001"),
					"level":    field("vip"),
				},
				Anomalies: []Anomaly{
					openAnomaly("a-c1-phone", "c-2001", "phone", "invalid_phone", "手机号包含空格，格式不合法"),
				},
			},
			{
				ID:   "c-2002",
				Name: "客户 2002",
				Fields: map[string]FieldState{
					"code":     field("cust-2002"),
					"fullName": field(" 武汉 江城物流 "),
					"phone":    field("13900002002"),
					"level":    field("normal"),
				},
				Anomalies: []Anomaly{
					openAnomaly("a-c2-code", "c-2002", "code", "case", "客户编码大小写不统一"),
					openAnomaly("a-c2-name", "c-2002", "fullName", "whitespace", "名称包含首尾多余空格"),
				},
			},
			{
				ID:   "c-2003",
				Name: "客户 2003",
				Fields: map[string]FieldState{
					"code":     field("CUST-2003"),
					"fullName": field("南京钟山文化"),
					"phone":    field("137-0000-2003"),
					"level":    field("normal"),
				},
				Anomalies: []Anomaly{
					openAnomaly("a-c3-phone", "c-2003", "phone", "invalid_phone", "手机号包含连字符，格式不合法"),
				},
			},
		},
	}

	return map[string]*Scenario{"orders": orders, "customers": customers}
}
