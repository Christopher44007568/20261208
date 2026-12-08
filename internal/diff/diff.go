package diff

import (
	"fmt"

	"fpdebug/internal/model"
)

// Source points back to the exact mutation or concurrent response that
// explains one diff entry, so every difference can be traced to its origin.
type Source struct {
	ID          string `json:"id"`
	Side        string `json:"side"`
	ChangeID    string `json:"changeId,omitempty"`
	ChangeKind  string `json:"changeKind,omitempty"`
	TargetID    string `json:"targetId,omitempty"`
	Selector    string `json:"selector,omitempty"`
	Description string `json:"description"`
	RecordID    string `json:"recordId"`
	RequestID   string `json:"requestId"`
}

// Entry is one traceable difference between two focus-path responses.
type Entry struct {
	ID       string `json:"id"`
	Group    string `json:"group"`
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	NodeID   string `json:"nodeId"`
	Label    string `json:"label"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Detail   string `json:"detail"`
	Source   Source `json:"source"`
}

// Report is the full comparison document.
type Report struct {
	SchemaVersion string   `json:"schemaVersion"`
	Name          string   `json:"name,omitempty"`
	A             Side     `json:"a"`
	B             Side     `json:"b"`
	Entries       []Entry  `json:"entries"`
	Sources       []Source `json:"sources"`
	Summary       Summary  `json:"summary"`
}

type Side struct {
	RecordID      string `json:"recordId"`
	RequestID     string `json:"requestId"`
	BatchID       string `json:"batchId,omitempty"`
	Title         string `json:"title"`
	MutationLabel string `json:"mutationLabel"`
	ClientSeq     int    `json:"clientSeq"`
}

type Summary struct {
	Total     int            `json:"total"`
	ByKind    map[string]int `json:"byKind"`
	Blockers  int            `json:"blockers"`
	Sources   int            `json:"sources"`
	Traceable int            `json:"traceable"`
}

type builder struct {
	entries []Entry
	sources map[string]Source
	seq     int
}

// Compare builds a fully traceable diff of two independent analyze responses.
func Compare(name string, a, b model.AnalyzeResponse) Report {
	bd := &builder{sources: map[string]Source{}}
	aNodes := indexNodes(a.Nodes)
	bNodes := indexNodes(b.Nodes)
	aTab := indexTab(a.TabOrder)
	bTab := indexTab(b.TabOrder)

	bd.anchorDiff(a, b)
	bd.stackDiff(a, b)
	bd.overlayDiff(a, b)
	bd.tabDiffs(a, b, aTab, bTab)
	bd.pathDiffs(a, b, aNodes, bNodes)
	bd.reasonDiffs(a, b, aNodes, bNodes)

	sources := bd.sourceList()
	blockers := 0
	byKind := map[string]int{}
	traceable := 0
	for _, entry := range bd.entries {
		byKind[entry.Kind]++
		if entry.Severity == "blocker" {
			blockers++
		}
		if entry.Source.ID != "" {
			traceable++
		}
	}
	return Report{
		SchemaVersion: "fpdebug/v1", Name: name,
		A: sideOf(a), B: sideOf(b), Entries: bd.entries, Sources: sources,
		Summary: Summary{Total: len(bd.entries), ByKind: byKind, Blockers: blockers,
			Sources: len(sources), Traceable: traceable},
	}
}

func sideOf(r model.AnalyzeResponse) Side {
	return Side{RecordID: r.RecordID, RequestID: r.RequestID, BatchID: r.BatchID,
		Title: r.Title, MutationLabel: r.MutationLabel, ClientSeq: r.ClientSeq}
}

func indexNodes(nodes []model.NodeResult) map[string]model.NodeResult {
	out := map[string]model.NodeResult{}
	for _, node := range nodes {
		out[node.NodeID] = node
	}
	return out
}

func indexTab(nodes []model.TabNode) map[string]model.TabNode {
	out := map[string]model.TabNode{}
	for _, node := range nodes {
		out[node.NodeID] = node
	}
	return out
}

func (bd *builder) nextID() string {
	bd.seq++
	return fmt.Sprintf("diff-%03d", bd.seq)
}

func (bd *builder) add(group, kind, severity, nodeID, label, before, after, detail string, source Source) {
	source.ID = bd.registerSource(source)
	bd.entries = append(bd.entries, Entry{
		ID: bd.nextID(), Group: group, Kind: kind, Severity: severity,
		NodeID: nodeID, Label: label, Before: before, After: after,
		Detail: detail, Source: source,
	})
}

func (bd *builder) registerSource(source Source) string {
	key := source.ChangeID + "|" + source.TargetID + "|" + source.RecordID + "|" + source.Description
	for id, existing := range bd.sources {
		if existing.ChangeID == source.ChangeID && existing.TargetID == source.TargetID &&
			existing.RecordID == source.RecordID && existing.Description == source.Description {
			_ = key
			return id
		}
	}
	id := fmt.Sprintf("src-%d", len(bd.sources)+1)
	bd.sources[id] = source
	return id
}

func (bd *builder) sourceList() []Source {
	out := make([]Source, 0, len(bd.sources))
	for i := 1; i <= len(bd.sources); i++ {
		out = append(out, bd.sources[fmt.Sprintf("src-%d", i)])
	}
	return out
}
