package table

// DefaultColumns defines a table with pinned edges and two aggregate columns.
func DefaultColumns() []*Column {
	return []*Column{
		{Key: "name", Title: "名称", Pinned: "left"},
		{Key: "owner", Title: "负责人"},
		{Key: "amount", Title: "金额", Aggregate: "sum"},
		{Key: "status", Title: "状态"},
		{Key: "remark", Title: "备注", Pinned: "right"},
	}
}

// SeedRecords builds a three-level tree with cross references.
func SeedRecords() []*Record {
	return []*Record{
		{ID: "r1", Name: "华东大区", ChildOrder: 0, Values: map[string]any{"owner": "陈静", "amount": 100.0, "status": "进行中"}},
		{ID: "r1-1", ParentID: "r1", Name: "上海团队", ChildOrder: 0, Values: map[string]any{"owner": "李雷", "amount": 50.0, "status": "进行中"}},
		{ID: "r1-1-1", ParentID: "r1-1", Name: "浦东项目", ChildOrder: 0, Values: map[string]any{"owner": "韩梅", "amount": 20.0, "status": "待审"}, Refs: []string{"r2-1"}},
		{ID: "r1-1-2", ParentID: "r1-1", Name: "浦西项目", ChildOrder: 1, Values: map[string]any{"owner": "王浩", "amount": 30.0, "status": "进行中"}},
		{ID: "r1-2", ParentID: "r1", Name: "杭州团队", ChildOrder: 1, Values: map[string]any{"owner": "赵敏", "amount": 40.0, "status": "进行中"}},
		{ID: "r2", Name: "华北大区", ChildOrder: 1, Values: map[string]any{"owner": "周岩", "amount": 200.0, "status": "进行中"}},
		{ID: "r2-1", ParentID: "r2", Name: "北京团队", ChildOrder: 0, Values: map[string]any{"owner": "孙莉", "amount": 80.0, "status": "已完成"}, Refs: []string{"r1-1-1"}},
		{ID: "r2-2", ParentID: "r2", Name: "天津团队", ChildOrder: 1, Values: map[string]any{"owner": "吴迪", "amount": 60.0, "status": "暂停"}},
	}
}
