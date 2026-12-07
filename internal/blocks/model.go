package blocks

// Block is one node of the nested block tree.
type Block struct {
	ID        string   `json:"id"`
	Type      string   `json:"type"`
	Text      string   `json:"text"`
	Collapsed bool     `json:"collapsed"`
	Children  []string `json:"children"`
}

// Ref is a directed reference from one block to another.
type Ref struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Document is the full editable state served by the Go service.
type Document struct {
	Blocks     []Block  `json:"blocks"`
	Order      []string `json:"order"`
	Refs       []Ref    `json:"refs"`
	PendingIDs []string `json:"pendingIds"`
}

// ValidTypes enumerates every legal block type.
var ValidTypes = map[string]bool{
	"text":    true,
	"heading": true,
	"todo":    true,
	"bullet":  true,
	"quote":   true,
	"code":    true,
}

// Sample builds the deterministic seed document used by the service.
func Sample() Document {
	return Document{
		Blocks: []Block{
			{ID: "b1", Type: "heading", Text: "项目规划", Collapsed: false, Children: []string{"b2", "b3"}},
			{ID: "b2", Type: "text", Text: "目标与范围", Collapsed: false, Children: []string{"b4"}},
			{ID: "b3", Type: "bullet", Text: "里程碑", Collapsed: false, Children: nil},
			{ID: "b4", Type: "todo", Text: "确认接口字段", Collapsed: false, Children: nil},
			{ID: "b5", Type: "text", Text: "风险登记", Collapsed: false, Children: []string{}},
		},
		Order:      []string{"b1", "b5"},
		Refs:       []Ref{{From: "b3", To: "b4"}},
		PendingIDs: []string{},
	}
}

// Find returns a pointer to the block with the given id, or nil.
func (d *Document) Find(id string) *Block {
	for i := range d.Blocks {
		if d.Blocks[i].ID == id {
			return &d.Blocks[i]
		}
	}
	return nil
}

// Has reports whether id exists among the live blocks.
func (d *Document) Has(id string) bool {
	return d.Find(id) != nil
}
