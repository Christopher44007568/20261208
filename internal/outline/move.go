package outline

// moveLocked performs the reorder and fixes references. It returns the list
// of link rewrites. Callers hold the lock and roll back on error.
//
// The destination index is interpreted against the destination child list
// after the moved node has been detached.
func (s *Store) moveLocked(op MoveOp, collapsed map[string]bool) ([]LinkChange, error) {
	srcFile, srcParent, srcIdx, node := s.findNodeLocked(op.NodeID)
	if node == nil {
		return nil, invalid("node %q not found", op.NodeID)
	}
	dstFile := s.findFileLocked(op.NewFileID)
	if dstFile == nil {
		return nil, invalid("file %q not found", op.NewFileID)
	}

	var dstParent *Node
	if op.NewParentID != "" {
		_, _, _, p := s.findNodeLocked(op.NewParentID)
		if p == nil {
			return nil, invalid("parent %q not found", op.NewParentID)
		}
		if op.NewParentID == op.NodeID || isDescendant(node, op.NewParentID) {
			return nil, invalid("cannot move a chapter into itself")
		}
		dstParent = p
	}

	// Capture anchors of the moved subtree before the move.
	oldAnchors := s.subtreeAnchorsLocked(srcFile, node)

	// Detach from the source list.
	if srcParent == nil {
		srcFile.Root = removeNode(srcFile.Root, srcIdx)
	} else {
		srcParent.Children = removeNode(srcParent.Children, srcIdx)
	}

	// Insert into the destination list.
	if dstParent == nil {
		dstFile.Root = insertNode(dstFile.Root, op.Index, node)
	} else {
		dstParent.Children = insertNode(dstParent.Children, op.Index, node)
	}

	// Level adjust (promote/demote), clamped to [1,6].
	node.Level += op.LevelDelta
	if node.Level < 1 {
		node.Level = 1
	}
	if node.Level > 6 {
		node.Level = 6
	}

	// Recompute anchors only for the moved subtree, then fix references.
	newAnchors := s.subtreeAnchorsLocked(dstFile, node)
	affected := s.fixRefsLocked(oldAnchors, newAnchors, collapsed)
	s.reindexLocked()
	return affected, nil
}

func removeNode(list []*Node, idx int) []*Node {
	out := make([]*Node, 0, len(list)-1)
	out = append(out, list[:idx]...)
	out = append(out, list[idx+1:]...)
	return out
}

func insertNode(list []*Node, idx int, n *Node) []*Node {
	if idx < 0 {
		idx = 0
	}
	if idx > len(list) {
		idx = len(list)
	}
	out := make([]*Node, 0, len(list)+1)
	out = append(out, list[:idx]...)
	out = append(out, n)
	out = append(out, list[idx:]...)
	return out
}

func isDescendant(n *Node, id string) bool {
	for _, c := range n.Children {
		if c.ID == id || isDescendant(c, id) {
			return true
		}
	}
	return false
}
