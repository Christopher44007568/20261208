package agg

// 分层维度定义：行轴 地区 > 门店，列轴 品类 > 产品。
type Member struct {
	Path   []string `json:"path"`
	Label  string   `json:"label"`
	Depth  int      `json:"depth"`
	Hidden bool     `json:"hidden,omitempty"`
}

// Fact 是一条原始事实记录。Amount 为 nil 表示该样本缺失数值。
type Fact struct {
	ID       int      `json:"id"`
	RowPath  []string `json:"rowPath"`
	ColPath  []string `json:"colPath"`
	Product  string   `json:"product"`
	Owner    string   `json:"owner"`
	Amount   *float64 `json:"amount"`
	Quantity int      `json:"quantity"`
}

// DataSet 是本地联调用的确定性数据集。
type DataSet struct {
	Rows     []Member `json:"rows"`
	Cols     []Member `json:"cols"`
	Facts    []Fact   `json:"facts"`
	Measures []string `json:"measures"`
}

var regionMembers = []Member{
	{Path: []string{"华东"}, Label: "华东", Depth: 0},
	{Path: []string{"华东", "上海店"}, Label: "上海店", Depth: 1},
	{Path: []string{"华东", "杭州店"}, Label: "杭州店", Depth: 1},
	{Path: []string{"华北"}, Label: "华北", Depth: 0},
	{Path: []string{"华北", "北京店"}, Label: "北京店", Depth: 1},
	{Path: []string{"华北", "天津店"}, Label: "天津店", Depth: 1},
	{Path: []string{"华南"}, Label: "华南", Depth: 0},
	{Path: []string{"华南", "广州店"}, Label: "广州店", Depth: 1},
	{Path: []string{"华南", "深圳店"}, Label: "深圳店", Depth: 1},
}

var categoryMembers = []Member{
	{Path: []string{"电子"}, Label: "电子", Depth: 0},
	{Path: []string{"电子", "手机"}, Label: "手机", Depth: 1},
	{Path: []string{"电子", "耳机"}, Label: "耳机", Depth: 1},
	{Path: []string{"家居"}, Label: "家居", Depth: 0},
	{Path: []string{"家居", "台灯"}, Label: "台灯", Depth: 1},
	{Path: []string{"家居", "沙发"}, Label: "沙发", Depth: 1},
	{Path: []string{"办公"}, Label: "办公", Depth: 0},
	{Path: []string{"办公", "键盘"}, Label: "键盘", Depth: 1},
}

func f64(v float64) *float64 { return &v }

// Generate 以固定种子生成带边界情形的事实表：
// 真实零值、缺失数值、无样本格子、被筛选维度引用的孤儿事实、重复产品。
func Generate() *DataSet {
	type seed struct {
		store, cat, product, owner string
		amount                     *float64
		qty                        int
	}
	storeRegion := map[string]string{
		"上海店": "华东", "杭州店": "华东",
		"北京店": "华北", "天津店": "华北",
		"广州店": "华南", "深圳店": "华南",
		// 已下架门店：不出现在行轴成员里，用于产生维度缺口。
		"重庆店": "西南",
	}
	seeds := []seed{
		// 上海店：手机有真实零值与正样本；耳机出现缺失数值。
		{"上海店", "电子", "手机", "Alice", f64(120), 2},
		{"上海店", "电子", "手机", "Bob", f64(0), 1},
		{"上海店", "电子", "手机", "Alice", f64(80), 1},
		{"上海店", "电子", "耳机", "Carol", nil, 3},
		{"上海店", "家居", "台灯", "Dan", f64(45), 5},
		// 杭州店：沙发全部为零，保证 sum=0 与无样本可区分。
		{"杭州店", "家居", "沙发", "Erin", f64(0), 0},
		{"杭州店", "家居", "沙发", "Erin", f64(0), 0},
		{"杭州店", "电子", "耳机", "Frank", f64(30), 4},
		{"杭州店", "办公", "键盘", "Frank", f64(60), 2},
		// 北京店：缺失数值与重复产品（唯一值计数边界）。
		{"北京店", "电子", "手机", "Grace", nil, 1},
		{"北京店", "电子", "手机", "Heidi", f64(200), 1},
		{"北京店", "家居", "台灯", "Ivan", f64(55), 2},
		{"北京店", "家居", "台灯", "Ivan", f64(25), 1},
		// 天津店：电子品类完全无样本。
		{"天津店", "办公", "键盘", "Judy", f64(70), 3},
		{"天津店", "家居", "沙发", "", f64(0), 0}, // 真实零
		// 广州店：键盘无样本；含孤儿事实（产品属于被隐藏品类办公的路径外产品）。
		{"广州店", "电子", "耳机", "Kevin", f64(90), 2},
		{"广州店", "家居", "台灯", "Laura", f64(40), 6},
		{"广州店", "办公", "键盘", "", f64(0), 0}, // 占位真实零
		{"广州店", "电子", "手机", "Mallory", f64(150), 1},
		// 深圳店：缺口事实 —— 门店不在行轴成员中（重庆店/西南）。
		{"重庆店", "电子", "手机", "Niaj", f64(110), 2},
		{"重庆店", "家居", "沙发", "Oscar", nil, 1},
		// 深圳店本体样本稀疏。
		{"深圳店", "办公", "键盘", "Peggy", f64(65), 2},
	}
	facts := make([]Fact, 0, len(seeds))
	for i, s := range seeds {
		facts = append(facts, Fact{
			ID:       i + 1,
			RowPath:  []string{storeRegion[s.store], s.store},
			ColPath:  []string{s.cat, s.product},
			Product:  s.product,
			Owner:    s.owner,
			Amount:   s.amount,
			Quantity: s.qty,
		})
	}
	return &DataSet{
		Rows:     regionMembers,
		Cols:     categoryMembers,
		Facts:    facts,
		Measures: []string{"amount", "quantity"},
	}
}
