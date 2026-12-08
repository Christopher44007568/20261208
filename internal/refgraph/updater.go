package refgraph

import (
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"
)

const maxUndoHistory = 50

// UndoEntry stores the committed snapshot that must be restored to reverse an
// operation, plus a human-readable label for the undo button.
type UndoEntry struct {
	Label  string    `json:"label"`
	Before GraphData `json:"before"`
}

// Updater is the "结构化引用图更新器". Every operation follows the same
// transactional shape:
//
//  1. load the committed snapshot and validate against business numbers;
//  2. mutate a private deep copy and re-classify the whole graph;
//  3. commit the complete next snapshot through the repository seam;
//  4. only then record the undo entry.
//
// Any failure before/during commit leaves the committed graph untouched, so
// the two views (graph and list) can never observe a half-finished update.
type Updater struct {
	repo    GraphRepository
	mu      sync.Mutex
	history []UndoEntry
}

// NewUpdater wraps a repository. A nil repository uses the in-memory seed.
func NewUpdater(repo GraphRepository) *Updater {
	if repo == nil {
		repo = NewMemoryRepository()
	}
	return &Updater{repo: repo, history: []UndoEntry{}}
}

// State returns the current committed snapshot with undo metadata filled in.
func (u *Updater) State() GraphData {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.viewLocked(u.repo.Snapshot())
}

func (u *Updater) viewLocked(g GraphData) GraphData {
	g.CanUndo = len(u.history) > 0
	if len(u.history) > 0 {
		g.UndoLabel = u.history[len(u.history)-1].Label
	} else {
		g.UndoLabel = ""
	}
	return g
}

// Dependencies lists every incoming reference of the target business number
// (all nodes that depend on it), enriched with the source node information.
func (u *Updater) Dependencies(bizNo string) ([]Dependency, Node, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	bizNo = strings.TrimSpace(bizNo)
	if bizNo == "" {
		return nil, Node{}, NewReason(ErrInvalidInput, "待删除目标的业务编号不能为空")
	}
	cur := u.repo.Snapshot()
	node, ok := FindNode(cur.Nodes, bizNo)
	if !ok {
		return nil, Node{}, NewReason(ErrNotFound,
			"业务编号 %q 匹配不到任何章节、术语或附件，无法列出依赖", bizNo)
	}

	deps := make([]Dependency, 0)
	for _, r := range cur.References {
		if r.TargetBizNo != bizNo {
			continue
		}
		deps = append(deps, Dependency{
			Reference:   r,
			SourceBizNo: r.SourceBizNo,
			SourceName:  r.SourceName,
			SourceKind:  r.SourceKind,
		})
	}
	return deps, node, nil
}

// Rename renames the node addressed by bizNo. Only valid incoming references
// have their citation text rewritten (old name -> new name). Circular
// incoming links are skipped and isolated; dangling targets are reported
// separately. The operation is atomic and fully undoable.
func (u *Updater) Rename(bizNo, newName string) (*RenameResult, GraphData, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	bizNo = strings.TrimSpace(bizNo)
	newName = strings.TrimSpace(newName)
	if bizNo == "" {
		return nil, GraphData{}, NewReason(ErrInvalidInput, "重命名目标的业务编号不能为空")
	}
	if newName == "" {
		return nil, GraphData{}, NewReason(ErrInvalidInput,
			"新名称不能为空；重命名已取消，图中目标与引用文本保持不变")
	}
	if utf8.RuneCountInString(newName) > 60 {
		return nil, GraphData{}, NewReason(ErrInvalidInput, "新名称最长为 60 个字符")
	}

	cur := u.repo.Snapshot()
	node, ok := FindNode(cur.Nodes, bizNo)
	if !ok {
		return nil, GraphData{}, NewReason(ErrNotFound,
			"业务编号 %q 匹配相同业务编号的数据失败：章节/术语/附件中均无此记录", bizNo)
	}

	// Renaming to the identical name is a safe no-op: no revision, no undo.
	if node.Name == newName {
		res := &RenameResult{
			OldName: node.Name, Target: node, Updated: []RenameChange{},
			Circular: []Reference{}, Health: cur.Health,
		}
		return res, u.viewLocked(cur), nil
	}

	next := CloneGraph(cur)
	oldName := node.Name
	changes := []RenameChange{}
	skippedCircular := []Reference{}

	for i := range next.References {
		r := &next.References[i]
		if r.TargetBizNo != bizNo {
			continue
		}
		switch r.Status {
		case StatusValid:
			rewritten := rewriteCitationText(r.Text, oldName, newName)
			if rewritten != r.Text {
				changes = append(changes, RenameChange{
					ReferenceID: r.ID, OldText: r.Text, NewText: rewritten,
				})
				r.Text = rewritten
			}
			// Refresh the denormalized target display name on the valid link.
			r.TargetName = newName
		case StatusCircular:
			// Circular links are isolated and frozen: neither citation text
			// nor cached endpoint names are rewritten by the rename.
			skippedCircular = append(skippedCircular, *r)
		case StatusDangling:
			// A link into an existing node cannot be dangling; keep the
			// branch explicit so future classification changes stay safe.
		}
	}

	for i := range next.Nodes {
		if next.Nodes[i].BizNo == bizNo {
			next.Nodes[i].Name = newName
			break
		}
	}

	// Rename is a targeted update: classification (status/cycle/dangling) is
	// unchanged and next.Health is already an independent deep copy of the
	// committed health summary. Only the valid-link texts/cached target names
	// above and the target node name change.
	next.Version = cur.Version + 1

	label := "重命名" + node.Kind.Label() + "「" + oldName + "」为「" + newName + "」"
	if err := u.commitLocked(cur, next, label); err != nil {
		return nil, GraphData{}, err
	}

	updatedNode, _ := FindNode(next.Nodes, bizNo)
	res := &RenameResult{
		OldName:       oldName,
		Target:        updatedNode,
		UpdatedCount:  len(changes),
		CircularCount: len(skippedCircular),
		DanglingCount: next.Health.DanglingCount,
		Updated:       changes,
		Circular:      skippedCircular,
		Health:        next.Health,
	}
	return res, u.viewLocked(u.repo.Snapshot()), nil
}

// AddReference creates a directed edge between two existing business numbers.
// An empty citation text defaults to the target name. Self-references are
// accepted and classified as circular so the marker is visible immediately.
func (u *Updater) AddReference(req AddReferenceRequest) (*AddResult, GraphData, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	sourceBiz := strings.TrimSpace(req.SourceBizNo)
	targetBiz := strings.TrimSpace(req.TargetBizNo)
	text := strings.TrimSpace(req.Text)
	if sourceBiz == "" || targetBiz == "" {
		return nil, GraphData{}, NewReason(ErrInvalidInput, "新增引用必须选择发起方与被引用目标的业务编号")
	}
	if utf8.RuneCountInString(text) > 80 {
		return nil, GraphData{}, NewReason(ErrInvalidInput, "引用文本最长为 80 个字符")
	}

	cur := u.repo.Snapshot()
	src, ok := FindNode(cur.Nodes, sourceBiz)
	if !ok {
		return nil, GraphData{}, NewReason(ErrNotFound,
			"发起方业务编号 %q 匹配不到章节/术语/附件数据", sourceBiz)
	}
	tgt, ok := FindNode(cur.Nodes, targetBiz)
	if !ok {
		return nil, GraphData{}, NewReason(ErrNotFound,
			"被引用目标业务编号 %q 匹配不到章节/术语/附件数据", targetBiz)
	}
	if text == "" {
		text = tgt.Name
	}
	if refExists(cur.References, sourceBiz, targetBiz, text) {
		return nil, GraphData{}, NewReason(ErrConflict,
			"相同发起方、目标与引用文本的引用已存在，请勿重复添加")
	}

	next := CloneGraph(cur)
	newRef := Reference{
		ID:          u.nextReferenceIDLocked(cur.References),
		SourceBizNo: sourceBiz,
		TargetBizNo: targetBiz,
		Text:        text,
	}
	next.References = append(next.References, newRef)
	next.References = Classify(next.Nodes, next.References)
	next.Health = BuildHealth(next.References)
	next.Version = cur.Version + 1

	label := "新增引用 " + src.Name + " → " + tgt.Name
	if err := u.commitLocked(cur, next, label); err != nil {
		return nil, GraphData{}, err
	}

	committed := u.repo.Snapshot()
	saved, ok := FindReference(committed.References, newRef.ID)
	if !ok {
		return nil, GraphData{}, NewReason(ErrRepository, "引用提交后在快照中找不到：%s", newRef.ID)
	}
	result := &AddResult{
		Reference: saved,
		Direction: Direction{
			Arrow:       "→",
			SourceBizNo: src.BizNo, SourceName: src.Name, SourceKind: src.Kind,
			TargetBizNo: tgt.BizNo, TargetName: tgt.Name, TargetKind: tgt.Kind,
			Label: src.Kind.Label() + "｜" + src.Name + " → " + tgt.Kind.Label() + "｜" + tgt.Name,
		},
	}
	return result, u.viewLocked(committed), nil
}

// DeleteNode removes a target after its dependencies were listed. Outgoing
// references of the removed node are removed together with it; incoming
// references are kept and re-classified as dangling and isolated.
func (u *Updater) DeleteNode(bizNo string) (*DeleteResult, GraphData, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	bizNo = strings.TrimSpace(bizNo)
	if bizNo == "" {
		return nil, GraphData{}, NewReason(ErrInvalidInput, "删除目标的业务编号不能为空")
	}
	cur := u.repo.Snapshot()
	node, ok := FindNode(cur.Nodes, bizNo)
	if !ok {
		return nil, GraphData{}, NewReason(ErrNotFound,
			"业务编号 %q 匹配不到任何章节、术语或附件，无法删除", bizNo)
	}

	next := CloneGraph(cur)
	removedOut := []string{}
	keptIncoming := []string{}
	keptRefs := make([]Reference, 0, len(next.References))
	for _, r := range next.References {
		switch {
		case r.SourceBizNo == bizNo:
			removedOut = append(removedOut, r.ID)
		case r.TargetBizNo == bizNo:
			keptIncoming = append(keptIncoming, r.ID)
			keptRefs = append(keptRefs, r)
		default:
			keptRefs = append(keptRefs, r)
		}
	}

	keptNodes := make([]Node, 0, len(next.Nodes)-1)
	for _, n := range next.Nodes {
		if n.BizNo != bizNo {
			keptNodes = append(keptNodes, n)
		}
	}
	next.Nodes = keptNodes
	next.References = keptRefs
	next.References = Classify(next.Nodes, next.References)
	next.Health = BuildHealth(next.References)
	next.Version = cur.Version + 1

	label := "删除" + node.Kind.Label() + "「" + node.Name + "」"
	if err := u.commitLocked(cur, next, label); err != nil {
		return nil, GraphData{}, err
	}

	removed := node
	result := &DeleteResult{
		RemovedNode:          &removed,
		RemovedReferenceIDs:  removedOut,
		DanglingReferenceIDs: keptIncoming,
	}
	return result, u.viewLocked(u.repo.Snapshot()), nil
}

// Undo reverses the most recent committed operation by restoring the exact
// pre-operation snapshot (original target names and reference texts).
func (u *Updater) Undo() (*UndoResult, GraphData, error) {
	u.mu.Lock()
	defer u.mu.Unlock()

	if len(u.history) == 0 {
		return nil, GraphData{}, NewReason(ErrConflict, "没有可撤销的操作")
	}
	entry := u.history[len(u.history)-1]
	cur := u.repo.Snapshot()

	restored := CloneGraph(entry.Before)
	restored.Version = cur.Version + 1
	restored.References = Classify(restored.Nodes, restored.References)
	restored.Health = BuildHealth(restored.References)

	if err := u.repo.Replace(restored); err != nil {
		return nil, GraphData{}, NewReason(ErrRepository, "撤销提交失败，原状态保持不变：%s", err.Error())
	}
	u.history = u.history[:len(u.history)-1]

	result := &UndoResult{Label: entry.Label, RestoredVersion: restored.Version}
	return result, u.viewLocked(u.repo.Snapshot()), nil
}

// Reset restores the deterministic sample graph and clears undo history.
func (u *Updater) Reset() GraphData {
	u.mu.Lock()
	defer u.mu.Unlock()
	seed := NewSeedGraph()
	_ = u.repo.Replace(seed)
	u.history = []UndoEntry{}
	return u.viewLocked(u.repo.Snapshot())
}

// commitLocked persists next and records the undo entry for cur. The caller
// must hold u.mu. Repository failure leaves history and committed state.
// untouched because next is a private copy and Replace is atomic.
func (u *Updater) commitLocked(cur, next GraphData, label string) error {
	if err := u.repo.Replace(next); err != nil {
		return NewReason(ErrRepository, "结构化引用图更新提交失败，已回滚到更新前状态：%s", err.Error())
	}
	u.history = append(u.history, UndoEntry{Label: label, Before: cur})
	if len(u.history) > maxUndoHistory {
		u.history = u.history[len(u.history)-maxUndoHistory:]
	}
	return nil
}

// nextReferenceIDLocked allocates a stable R-10xx id after the seed range.
func (u *Updater) nextReferenceIDLocked(refs []Reference) string {
	max := 1000
	for _, r := range refs {
		var n int
		if _, err := fmt.Sscanf(r.ID, "R-%d", &n); err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("R-%d", max+1)
}

func rewriteCitationText(text, oldName, newName string) string {
	if oldName == "" || !strings.Contains(text, oldName) {
		// The citation does not mention the old name verbatim; the link is
		// still a valid link but there is no name token to rewrite.
		return text
	}
	return strings.ReplaceAll(text, oldName, newName)
}

func refExists(refs []Reference, source, target, text string) bool {
	for _, r := range refs {
		if r.SourceBizNo == source && r.TargetBizNo == target && r.Text == text {
			return true
		}
	}
	return false
}

// FindReference returns the reference with the given id.
func FindReference(refs []Reference, id string) (Reference, bool) {
	for _, r := range refs {
		if r.ID == id {
			return r, true
		}
	}
	return Reference{}, false
}
