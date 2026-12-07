package blocks

import (
	"fmt"
	"strings"
	"sync"
)

// NotCompleted identifies a single item that an operation could not finish.
type NotCompleted struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// OperationResult reports exactly what finished and what remains unfinished.
type OperationResult struct {
	CompletedIDs []string       `json:"completedIds"`
	NotCompleted []NotCompleted `json:"notCompleted"`
	Document     *Document      `json:"document"`
}

// Store is the mutex-guarded in-memory backend.
type Store struct {
	mu      sync.Mutex
	doc     Document
	pending []Block
}

func NewStore(doc Document) *Store {
	if doc.Blocks == nil {
		doc = Sample()
	}
	return &Store{doc: doc, pending: []Block{}}
}

// Snapshot returns copies safe to serialize.
func (s *Store) Snapshot() (Document, []Block) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneDoc(s.doc), cloneBlocks(s.pending)
}

// Filtered returns root-level blocks matching the keyword and optional type.
// A filter that matches nothing is an empty result, not an error.
func (s *Store) Filtered(keyword, typeFilter string) ([]Block, Document) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc := cloneDoc(s.doc)
	keyword = strings.TrimSpace(strings.ToLower(keyword))
	matched := []Block{}
	for _, id := range doc.Order {
		b := doc.Find(id)
		if b == nil {
			continue
		}
		if typeFilter != "" && b.Type != typeFilter {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(b.Text), keyword) {
			continue
		}
		matched = append(matched, *b)
	}
	return matched, doc
}

// Convert changes the type of every id while preserving block identity
// (id, text, children and collapsed state are untouched).
func (s *Store) Convert(ids []string, toType string) OperationResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := OperationResult{CompletedIDs: []string{}, NotCompleted: []NotCompleted{}, Document: docPtr(s.doc)}
	if !ValidTypes[toType] {
		res.NotCompleted = append(res.NotCompleted, NotCompleted{ID: "*", Reason: "unsupported target type: " + toType})
		return res
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		b := s.doc.Find(id)
		if b == nil {
			res.NotCompleted = append(res.NotCompleted, NotCompleted{ID: id, Reason: "block not found"})
			continue
		}
		b.Type = toType
		res.CompletedIDs = append(res.CompletedIDs, id)
	}
	res.Document = docPtr(s.doc)
	return res
}

// Move relocates blockID relative to targetID.
// Position is one of: "before", "after", "inside".
func (s *Store) Move(blockID, targetID, position string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if blockID == targetID {
		return fmt.Errorf("cannot move a block onto itself")
	}
	b := s.doc.Find(blockID)
	if b == nil {
		return fmt.Errorf("block %q not found", blockID)
	}
	target := s.doc.Find(targetID)
	if target == nil {
		return fmt.Errorf("target %q not found", targetID)
	}
	if position == "inside" && s.isDescendant(blockID, targetID) {
		return fmt.Errorf("refusing to move %q inside its own descendant %q", blockID, targetID)
	}
	if position != "before" && position != "after" && position != "inside" {
		return fmt.Errorf("unknown position %q", position)
	}

	// Detach from the current parent or root order.
	s.detach(blockID)

	switch position {
	case "inside":
		target.Children = append(target.Children, blockID)
	case "before":
		s.insertSibling(blockID, targetID, true)
	case "after":
		s.insertSibling(blockID, targetID, false)
	}
	return nil
}

// Delete removes id. Any descendants are placed in the pending area first so
// that deleting a parent never silently destroys nested work.
func (s *Store) Delete(id string) OperationResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := OperationResult{CompletedIDs: []string{}, NotCompleted: []NotCompleted{}}
	b := s.doc.Find(id)
	if b == nil {
		res.NotCompleted = append(res.NotCompleted, NotCompleted{ID: id, Reason: "block not found"})
		res.Document = docPtr(s.doc)
		return res
	}

	// Children (and their subtrees) go to pending before the parent is removed.
	for _, childID := range append([]string{}, b.Children...) {
		s.moveSubtreeToPending(childID, &res)
	}

	// Capture the parent before removeBlock reslices the backing array, which
	// would otherwise leave b pointing at a different block.
	parentCopy := Block{ID: b.ID, Type: b.Type, Text: b.Text,
		Collapsed: b.Collapsed, Children: append([]string{}, b.Children...)}
	s.detach(id)
	s.removeBlock(id)
	// Every deleted block, parent or leaf, is retained so deletion is recoverable.
	s.pending = append(s.pending, parentCopy)
	res.CompletedIDs = append(res.CompletedIDs, id)
	res.Document = docPtr(s.doc)
	return res
}

// Pending lists blocks currently held in the pending area.
func (s *Store) Pending() []Block {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneBlocks(s.pending)
}

// Restore brings a pending block and its stored subtree back as a root-level
// block. Every descendant still held in pending is restored together.
func (s *Store) Restore(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, ok := s.takePending(id)
	if !ok {
		return fmt.Errorf("pending block %q not found", id)
	}
	var restoreRecursive func(b Block)
	restoreRecursive = func(b Block) {
		s.doc.Blocks = append(s.doc.Blocks, b)
		for _, childID := range b.Children {
			if child, found := s.takePending(childID); found {
				restoreRecursive(child)
			}
		}
	}
	restoreRecursive(root)
	s.doc.Order = append(s.doc.Order, root.ID)
	return nil
}

func (s *Store) takePending(id string) (Block, bool) {
	for i := range s.pending {
		if s.pending[i].ID == id {
			b := s.pending[i]
			s.pending = append(s.pending[:i], s.pending[i+1:]...)
			return b, true
		}
	}
	return Block{}, false
}

// Purge permanently removes a pending block and any descendants stored with it.
func (s *Store) Purge(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	root, ok := s.takePending(id)
	if !ok {
		return fmt.Errorf("pending block %q not found", id)
	}
	purged := map[string]bool{root.ID: true}
	var purgeRecursive func(b Block)
	purgeRecursive = func(b Block) {
		for _, childID := range b.Children {
			if child, found := s.takePending(childID); found {
				purged[child.ID] = true
				purgeRecursive(child)
			}
		}
	}
	purgeRecursive(root)
	kept := s.doc.Refs[:0]
	for _, r := range s.doc.Refs {
		if !purged[r.To] && !purged[r.From] {
			kept = append(kept, r)
		}
	}
	s.doc.Refs = kept
	return nil
}

// --- internal helpers (caller must hold s.mu) ---

func (s *Store) isDescendant(ancestorID, maybeDesc string) bool {
	ancestor := s.doc.Find(ancestorID)
	if ancestor == nil {
		return false
	}
	for _, cid := range ancestor.Children {
		if cid == maybeDesc || s.contains(cid, maybeDesc) {
			return true
		}
	}
	return false
}

// contains reports whether targetID appears anywhere in the subtree rooted at rootID.
func (s *Store) contains(rootID, targetID string) bool {
	node := s.doc.Find(rootID)
	if node == nil {
		return false
	}
	for _, cid := range node.Children {
		if cid == targetID || s.contains(cid, targetID) {
			return true
		}
	}
	return false
}

func (s *Store) detach(id string) {
	for i := range s.doc.Order {
		if s.doc.Order[i] == id {
			s.doc.Order = append(s.doc.Order[:i], s.doc.Order[i+1:]...)
			return
		}
	}
	for _, b := range s.doc.Blocks {
		for i := range b.Children {
			if b.Children[i] == id {
				b.Children = append(b.Children[:i], b.Children[i+1:]...)
				return
			}
		}
	}
}

func (s *Store) insertSibling(blockID, targetID string, before bool) {
	parentChildren, index := s.locateSiblingSlot(targetID)
	offset := 0
	if !before {
		offset = 1
	}
	*parentChildren = append((*parentChildren)[:index+offset],
		append([]string{blockID}, (*parentChildren)[index+offset:]...)...)
}

func (s *Store) locateSiblingSlot(targetID string) (*[]string, int) {
	for i, id := range s.doc.Order {
		if id == targetID {
			return &s.doc.Order, i
		}
	}
	for i := range s.doc.Blocks {
		for j, cid := range s.doc.Blocks[i].Children {
			if cid == targetID {
				return &s.doc.Blocks[i].Children, j
			}
		}
	}
	return &s.doc.Order, len(s.doc.Order)
}

func (s *Store) removeBlock(id string) {
	for i := range s.doc.Blocks {
		if s.doc.Blocks[i].ID == id {
			s.doc.Blocks = append(s.doc.Blocks[:i], s.doc.Blocks[i+1:]...)
			return
		}
	}
}

func (s *Store) moveSubtreeToPending(id string, res *OperationResult) {
	b := s.doc.Find(id)
	if b == nil {
		return
	}
	for _, childID := range append([]string{}, b.Children...) {
		s.moveSubtreeToPending(childID, res)
	}
	s.detach(id)
	stored := *b
	stored.Children = append([]string{}, b.Children...)
	s.pending = append(s.pending, stored)
	s.removeBlock(id)
	res.CompletedIDs = append(res.CompletedIDs, id)
}

func cloneDoc(d Document) Document {
	out := Document{
		Blocks:     cloneBlocks(d.Blocks),
		Order:      append([]string{}, d.Order...),
		Refs:       append([]Ref{}, d.Refs...),
		PendingIDs: append([]string{}, d.PendingIDs...),
	}
	return out
}

func docPtr(d Document) *Document {
	cloned := cloneDoc(d)
	return &cloned
}

func cloneBlocks(in []Block) []Block {
	out := make([]Block, 0, len(in))
	for _, b := range in {
		out = append(out, Block{
			ID: b.ID, Type: b.Type, Text: b.Text, Collapsed: b.Collapsed,
			Children: append([]string{}, b.Children...),
		})
	}
	return out
}
