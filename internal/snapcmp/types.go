// Package snapcmp 实现页面状态快照的领域模型、字段级校验、差异计算，
// 以及本地联调用的固定测试响应与带版本守卫的可取消对比任务。
package snapcmp

// SchemaVersion 是快照文档结构版本，写入每份快照元数据。
const SchemaVersion = "snapcmp/1"

// FixtureVersion 是 Go 响应服务所持有的联调资源版本。
// 固定测试响应本身永远不变；版本是重新执行前需要确认的并发令牌。
const FixtureVersion = "snapcmp-fixture-v1"

// PageState 是被捕获的页面状态：路由、筛选、展开项、表单草稿与滚动位置。
type PageState struct {
	Route     RouteState  `json:"route"`
	Filters   Filters     `json:"filters"`
	Expanded  []string    `json:"expanded"`
	FormDraft FormDraft   `json:"formDraft"`
	Scroll    ScrollState `json:"scroll"`
}

// RouteState 对应页面 hash 路由及其 query。
type RouteState struct {
	Hash  string            `json:"hash"`
	Path  string            `json:"path"`
	Query map[string]string `json:"query"`
}

// Filters 是订单工作台的筛选条件。空字符串表示“全部”。
type Filters struct {
	Keyword string `json:"keyword"`
	Status  string `json:"status"`
	Channel string `json:"channel"`
}

// FormDraft 是新建订单表单的未提交草稿。
type FormDraft struct {
	Customer string `json:"customer"`
	Product  string `json:"product"`
	Quantity int    `json:"quantity"`
	Priority string `json:"priority"`
	Note     string `json:"note"`
}

// ScrollState 记录页面与列表滚动容器的位置（像素）。
type ScrollState struct {
	Worklist int `json:"worklist"`
	Page     int `json:"page"`
}

// SnapshotRecord 是一份已入库的快照：原始文档经过校验，
// State 是清洗后的可用状态，Issues 是逐字段的损坏定位。
type SnapshotRecord struct {
	ID           string       `json:"id"`
	Label        string       `json:"label,omitempty"`
	CreatedAt    string       `json:"createdAt"`
	Schema       string       `json:"schemaVersion"`
	Source       string       `json:"source"`
	CaptureSeq   int64        `json:"captureSeq,omitempty"`
	State        PageState    `json:"state"`
	Issues       []FieldIssue `json:"issues,omitempty"`
	CorruptPaths []string     `json:"corruptPaths,omitempty"`
}

// FieldIssue 把损坏定位到具体字段路径。Path 使用点分路径，
// 数组元素使用下标，例如 formDraft.quantity、expanded[2]。
type FieldIssue struct {
	Path    string `json:"path"`
	Label   string `json:"label,omitempty"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Value   any    `json:"value,omitempty"`
}

// Change 是一个字段路径上的差异。
type Change struct {
	Path      string   `json:"path"`
	Category  string   `json:"category"`
	Label     string   `json:"label"`
	Kind      string   `json:"kind"`
	Old       any      `json:"old,omitempty"`
	New       any      `json:"new,omitempty"`
	Added     []string `json:"added,omitempty"`
	Removed   []string `json:"removed,omitempty"`
	CorruptIn string   `json:"corruptIn,omitempty"`
}

// DiffResult 是两次快照的字段级对比结果。
type DiffResult struct {
	BaseID      string   `json:"baseId,omitempty"`
	HeadID      string   `json:"headId,omitempty"`
	Changes     []Change `json:"changes"`
	ChangeCount int      `json:"changeCount"`
}

// FieldDef 描述一个叶子字段的校验规则与中文展示名。
type FieldDef struct {
	Path     string
	Label    string
	Category string
	Type     string // string | int | stringArray | stringMap
	Enum     []string
	Min      float64
	Max      float64
	MaxLen   int
}

// FieldDefs 是快照字段契约，Go 与前端 core.js 保持同一份规则。
var FieldDefs = []FieldDef{
	{Path: "route.hash", Label: "路由 Hash", Category: "route", Type: "string", MaxLen: 200},
	{Path: "route.path", Label: "路由路径", Category: "route", Type: "string", MaxLen: 200},
	{Path: "route.query", Label: "路由查询参数", Category: "route", Type: "stringMap"},
	{Path: "filters.keyword", Label: "筛选关键词", Category: "filters", Type: "string", MaxLen: 100},
	{Path: "filters.status", Label: "订单状态筛选", Category: "filters", Type: "string",
		Enum: []string{"", "pending", "shipped", "done", "cancelled"}},
	{Path: "filters.channel", Label: "渠道筛选", Category: "filters", Type: "string",
		Enum: []string{"", "web", "miniprogram", "store"}},
	{Path: "expanded", Label: "展开项", Category: "expanded", Type: "stringArray"},
	{Path: "formDraft.customer", Label: "草稿客户", Category: "formDraft", Type: "string", MaxLen: 50},
	{Path: "formDraft.product", Label: "草稿产品", Category: "formDraft", Type: "string", MaxLen: 80},
	{Path: "formDraft.quantity", Label: "草稿数量", Category: "formDraft", Type: "int", Min: 1, Max: 9999},
	{Path: "formDraft.priority", Label: "草稿优先级", Category: "formDraft", Type: "string",
		Enum: []string{"low", "normal", "high"}},
	{Path: "formDraft.note", Label: "草稿备注", Category: "formDraft", Type: "string", MaxLen: 500},
	{Path: "scroll.worklist", Label: "列表滚动位置", Category: "scroll", Type: "int", Min: 0, Max: 1_000_000},
	{Path: "scroll.page", Label: "页面滚动位置", Category: "scroll", Type: "int", Min: 0, Max: 1_000_000},
}

// CategoryNames 是分类的中文名称与排序。
var CategoryNames = map[string]string{
	"route":     "路由",
	"filters":   "筛选",
	"expanded":  "展开项",
	"formDraft": "表单草稿",
	"scroll":    "滚动位置",
}

// CategoryOrder 控制差异与字段列表的展示顺序。
var CategoryOrder = []string{"route", "filters", "expanded", "formDraft", "scroll"}

// DefaultState 返回一份字段完整的默认页面状态，损坏字段清洗时使用。
func DefaultState() PageState {
	return PageState{
		Route:    RouteState{Hash: "#/orders", Path: "/orders", Query: map[string]string{}},
		Filters:  Filters{Keyword: "", Status: "", Channel: ""},
		Expanded: []string{},
		FormDraft: FormDraft{
			Customer: "", Product: "", Quantity: 1, Priority: "normal", Note: "",
		},
		Scroll: ScrollState{Worklist: 0, Page: 0},
	}
}

// FixedTestResponse 是联调服务每次都原样返回的测试响应。
// 内容是一对固定快照，供对比器重复执行同一套差异计算。
func FixedTestResponse() map[string]any {
	base := SnapshotRecord{
		ID:        "fixture-base",
		Label:     "联调固定响应 · 基线",
		CreatedAt: "2026-12-08T08:00:00+08:00",
		Schema:    SchemaVersion,
		Source:    "fixture",
		State: PageState{
			Route:     RouteState{Hash: "#/orders?tab=all", Path: "/orders", Query: map[string]string{"tab": "all"}},
			Filters:   Filters{Keyword: "星河", Status: "pending", Channel: "web"},
			Expanded:  []string{"ORD-1001", "ORD-1002"},
			FormDraft: FormDraft{Customer: "星河科技", Product: "企业版席位", Quantity: 2, Priority: "normal", Note: "初始草稿"},
			Scroll:    ScrollState{Worklist: 120, Page: 0},
		},
	}
	head := SnapshotRecord{
		ID:        "fixture-head",
		Label:     "联调固定响应 · 对照",
		CreatedAt: "2026-12-08T08:05:00+08:00",
		Schema:    SchemaVersion,
		Source:    "fixture",
		State: PageState{
			Route:     RouteState{Hash: "#/orders?tab=shipping", Path: "/orders", Query: map[string]string{"tab": "shipping"}},
			Filters:   Filters{Keyword: "星河", Status: "shipped", Channel: "web"},
			Expanded:  []string{"ORD-1002", "ORD-1003"},
			FormDraft: FormDraft{Customer: "星河科技", Product: "企业版席位", Quantity: 5, Priority: "high", Note: "周五前开通"},
			Scroll:    ScrollState{Worklist: 480, Page: 24},
		},
	}
	return map[string]any{
		"status":    "ok",
		"kind":      "page-state-snapshot-test-response",
		"repeated":  true,
		"message":   "本地联调固定测试响应：服务每次返回完全相同的内容",
		"snapshots": []SnapshotRecord{base, head},
	}
}
