package refgraph

// Kind is the type of a document node that can participate in references.
type Kind string

const (
	KindChapter    Kind = "chapter"    // 章节
	KindTerm       Kind = "term"       // 术语
	KindAttachment Kind = "attachment" // 附件
)

// Label returns the Chinese display label for a node kind.
func (k Kind) Label() string {
	switch k {
	case KindChapter:
		return "章节"
	case KindTerm:
		return "术语"
	case KindAttachment:
		return "附件"
	default:
		return string(k)
	}
}

// ValidKind reports whether k is one of the supported node kinds.
func ValidKind(k Kind) bool {
	return k == KindChapter || k == KindTerm || k == KindAttachment
}

// Status is the classified health state of a reference edge.
type Status string

const (
	StatusValid    Status = "valid"    // 有效链接：两端业务编号都能匹配，且不在循环链中
	StatusCircular Status = "circular" // 循环引用：位于有向环上，重命名时隔离不改写
	StatusDangling Status = "dangling" // 悬空目标：目标业务编号匹配不到任何节点
)

// Label returns the Chinese display label for a reference status.
func (s Status) Label() string {
	switch s {
	case StatusValid:
		return "有效"
	case StatusCircular:
		return "循环引用"
	case StatusDangling:
		return "悬空目标"
	default:
		return string(s)
	}
}

// Node is a chapter, term or attachment identified by a stable business
// number (BizNo). Renaming changes Name only; BizNo stays the matching key.
type Node struct {
	BizNo  string `json:"bizNo"`
	Kind   Kind   `json:"kind"`
	Name   string `json:"name"`
	Doc    string `json:"doc,omitempty"`
	Remark string `json:"remark,omitempty"`
}

// Reference is a directed citation from SourceBizNo to TargetBizNo. Text is
// the human-facing citation text stored on the link (for example the title a
// reader sees). Status/Reason and the denormalized names are filled by the
// classifier so every view renders the same committed picture.
type Reference struct {
	ID          string `json:"id"`
	SourceBizNo string `json:"sourceBizNo"`
	TargetBizNo string `json:"targetBizNo"`
	Text        string `json:"text"`

	Status   Status `json:"status"`
	Cycle    bool   `json:"cycle"`
	Dangling bool   `json:"dangling"`
	Reason   string `json:"reason,omitempty"`

	SourceName string `json:"sourceName,omitempty"`
	SourceKind Kind   `json:"sourceKind,omitempty"`
	TargetName string `json:"targetName,omitempty"`
	TargetKind Kind   `json:"targetKind,omitempty"`
}

// Health summarizes the classified reference graph for the header chips and
// the rename result sections.
type Health struct {
	ValidCount    int         `json:"validCount"`
	CircularCount int         `json:"circularCount"`
	DanglingCount int         `json:"danglingCount"`
	CircularRefs  []Reference `json:"circularRefs"`
	DanglingRefs  []Reference `json:"danglingRefs"`
}

// GraphData is the single committed snapshot shared by the graph view and the
// list view. The frontend never merges partial updates; it adopts a whole
// GraphData only after the updater commits.
type GraphData struct {
	Version    int         `json:"version"`
	Nodes      []Node      `json:"nodes"`
	References []Reference `json:"references"`
	Health     Health      `json:"health"`
	CanUndo    bool        `json:"canUndo"`
	UndoLabel  string      `json:"undoLabel,omitempty"`
}

// RenameChange records one valid reference text rewrite for undo/audit.
type RenameChange struct {
	ReferenceID string `json:"referenceId"`
	OldText     string `json:"oldText"`
	NewText     string `json:"newText"`
}

// RenameResult describes the outcome of renaming one target.
type RenameResult struct {
	OldName       string         `json:"oldName"`
	Target        Node           `json:"target"`
	UpdatedCount  int            `json:"updatedCount"`
	CircularCount int            `json:"circularCount"`
	DanglingCount int            `json:"danglingCount"`
	Updated       []RenameChange `json:"updated"`
	Circular      []Reference    `json:"circular"`
	Health        Health         `json:"health"`
}

// AddReferenceRequest is the input for creating a directed reference.
type AddReferenceRequest struct {
	SourceBizNo string `json:"sourceBizNo"`
	TargetBizNo string `json:"targetBizNo"`
	Text        string `json:"text"`
}

// Direction describes the automatically shown arrow direction of a new edge.
type Direction struct {
	Arrow       string `json:"arrow"`
	SourceBizNo string `json:"sourceBizNo"`
	SourceName  string `json:"sourceName"`
	SourceKind  Kind   `json:"sourceKind"`
	TargetBizNo string `json:"targetBizNo"`
	TargetName  string `json:"targetName"`
	TargetKind  Kind   `json:"targetKind"`
	Label       string `json:"label"`
}

// AddResult returns the committed reference and its displayed direction.
type AddResult struct {
	Reference Reference `json:"reference"`
	Direction Direction `json:"direction"`
}

// Dependency is one incoming reference that depends on a deletion target.
type Dependency struct {
	Reference   Reference `json:"reference"`
	SourceBizNo string    `json:"sourceBizNo"`
	SourceName  string    `json:"sourceName"`
	SourceKind  Kind      `json:"sourceKind"`
}

// DeleteResult reports what removal changed. Outgoing links are removed with
// the node; incoming links are retained and isolated as dangling.
type DeleteResult struct {
	RemovedNode          *Node    `json:"removedNode"`
	RemovedReferenceIDs  []string `json:"removedReferenceIds"`
	DanglingReferenceIDs []string `json:"danglingReferenceIds"`
}

// UndoResult labels the restored operation.
type UndoResult struct {
	Label           string `json:"label"`
	RestoredVersion int    `json:"restoredVersion"`
}

// SeedNodes is the deterministic sample document: three chapters, two terms
// and two attachments, all addressed by stable business numbers.
func SeedNodes() []Node {
	return []Node{
		{BizNo: "CH-001", Kind: KindChapter, Name: "产品概述", Doc: "产品手册", Remark: "手册第一章"},
		{BizNo: "CH-002", Kind: KindChapter, Name: "登录与认证", Doc: "产品手册", Remark: "登录流程章节"},
		{BizNo: "CH-003", Kind: KindChapter, Name: "数据导出", Doc: "产品手册", Remark: "导出功能章节"},
		{BizNo: "TERM-001", Kind: KindTerm, Name: "访问令牌", Doc: "术语表"},
		{BizNo: "TERM-002", Kind: KindTerm, Name: "多因素认证", Doc: "术语表"},
		{BizNo: "ATT-001", Kind: KindAttachment, Name: "架构图.png", Doc: "附件库"},
		{BizNo: "ATT-002", Kind: KindAttachment, Name: "导出模板.xlsx", Doc: "附件库"},
	}
}

// SeedReferences is the raw sample graph. Classification turns the two
// mutually-referencing pairs into four circular edges, R-1007 points at the
// missing business number ATT-900 and is dangling, and the remaining four
// edges are valid.
func SeedReferences() []Reference {
	return []Reference{
		{ID: "R-1001", SourceBizNo: "CH-001", TargetBizNo: "CH-002", Text: "登录与认证"},
		{ID: "R-1002", SourceBizNo: "CH-001", TargetBizNo: "TERM-001", Text: "访问令牌"},
		{ID: "R-1003", SourceBizNo: "CH-002", TargetBizNo: "TERM-002", Text: "多因素认证"},
		{ID: "R-1004", SourceBizNo: "TERM-002", TargetBizNo: "CH-002", Text: "登录与认证"},
		{ID: "R-1005", SourceBizNo: "CH-003", TargetBizNo: "ATT-002", Text: "导出模板.xlsx"},
		{ID: "R-1006", SourceBizNo: "CH-003", TargetBizNo: "ATT-001", Text: "架构图.png"},
		{ID: "R-1007", SourceBizNo: "CH-001", TargetBizNo: "ATT-900", Text: "旧版截图（已归档）"},
		{ID: "R-1008", SourceBizNo: "ATT-001", TargetBizNo: "CH-001", Text: "产品概述"},
		{ID: "R-1009", SourceBizNo: "TERM-001", TargetBizNo: "CH-001", Text: "产品概述"},
	}
}

// NewSeedGraph returns the classified v1 sample snapshot.
func NewSeedGraph() GraphData {
	nodes := SeedNodes()
	refs := Classify(nodes, SeedReferences())
	return GraphData{Version: 1, Nodes: nodes, References: refs, Health: BuildHealth(refs)}
}
