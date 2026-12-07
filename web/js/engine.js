// Pure block-tree engine. No DOM access here so every rule can be unit tested
// under Node and reused by the browser UI.

export const VALID_TYPES = ['text', 'heading', 'todo', 'bullet', 'quote', 'code'];

let idCounter = 0;
export function newId(prefix = 'b') {
  idCounter += 1;
  return `${prefix}-local-${Date.now().toString(36)}-${idCounter}`;
}

export function createBlock(partial = {}) {
  return {
    id: partial.id || newId(),
    type: partial.type || 'text',
    text: partial.text || '',
    collapsed: Boolean(partial.collapsed),
    children: partial.children ? [...partial.children] : [],
  };
}

export function createDocument(blocks = [], order = [], refs = []) {
  const state = {
    blocks,
    order: order.length ? order : blocks.filter((b) => !hasParent(blocks, b.id)).map((b) => b.id),
    refs,
    pending: [],
  };
  assertNoDuplicateBlocks(state);
  return state;
}

function hasParent(blocks, id) {
  return blocks.some((b) => b.children.includes(id));
}

export function findBlock(state, id) {
  return state.blocks.find((b) => b.id === id) || null;
}

// Invariant guard: a block id may appear exactly once across the live tree
// and the pending area. Any drag bug that duplicates content fails loudly.
export function assertNoDuplicateBlocks(state) {
  const seen = new Set();
  const check = (id) => {
    if (seen.has(id)) {
      throw new Error(`duplicate block detected: ${id}`);
    }
    seen.add(id);
  };
  state.blocks.forEach((b) => check(b.id));
  state.pending.forEach((b) => check(b.id));
  const allIds = new Set([...state.blocks.map((b) => b.id), ...state.pending.map((b) => b.id)]);
  const checkRef = (id, location) => {
    if (!allIds.has(id)) {
      throw new Error(`dangling ${location} reference: ${id}`);
    }
  };
  state.order.forEach((id) => checkRef(id, 'root-order'));
  state.blocks.forEach((b) => b.children.forEach((id) => checkRef(id, 'child')));
}

// IME composition guard. While a composition session is active every drag
// must be refused so an in-flight composition cannot fork block content.
export function canStartDrag(compositionActive, event) {
  if (compositionActive) {
    return false;
  }
  if (event && typeof event.isComposing === 'boolean' && event.isComposing) {
    return false;
  }
  return true;
}

function locateSlot(state, targetId) {
  const rootIndex = state.order.indexOf(targetId);
  if (rootIndex >= 0) {
    return { list: state.order, index: rootIndex };
  }
  for (const block of state.blocks) {
    const index = block.children.indexOf(targetId);
    if (index >= 0) {
      return { list: block.children, index };
    }
  }
  return { list: state.order, index: state.order.length };
}

function detach(state, id) {
  const rootIndex = state.order.indexOf(id);
  if (rootIndex >= 0) {
    state.order.splice(rootIndex, 1);
    return;
  }
  for (const block of state.blocks) {
    const index = block.children.indexOf(id);
    if (index >= 0) {
      block.children.splice(index, 1);
      return;
    }
  }
}

export function isDescendant(state, ancestorId, maybeDescId) {
  const ancestor = findBlock(state, ancestorId);
  if (!ancestor) {
    return false;
  }
  const walk = (id) => {
    const node = findBlock(state, id);
    if (!node) {
      return false;
    }
    return node.children.some((childId) => childId === maybeDescId || walk(childId));
  };
  return ancestor.children.some((childId) => childId === maybeDescId || walk(childId));
}

// Move a block (with subtree, refs and collapse state) relative to a target.
// position: 'before' | 'after' | 'inside'. Refuses cycles, self moves and
// drags attempted during an IME composition.
export function moveBlock(state, blockId, targetId, position, compositionActive = false, event = null) {
  if (!canStartDrag(compositionActive, event)) {
    return { ok: false, reason: 'ime_composition', notCompleted: [{ id: blockId, reason: 'IME composition in progress' }] };
  }
  if (blockId === targetId) {
    return { ok: false, reason: 'self_move', notCompleted: [{ id: blockId, reason: 'cannot move onto itself' }] };
  }
  const block = findBlock(state, blockId);
  const target = findBlock(state, targetId);
  if (!block || !target) {
    return { ok: false, reason: 'not_found', notCompleted: [{ id: blockId, reason: 'block or target not found' }] };
  }
  if (!['before', 'after', 'inside'].includes(position)) {
    return { ok: false, reason: 'bad_position', notCompleted: [{ id: blockId, reason: `unknown position ${position}` }] };
  }
  if (position === 'inside' && isDescendant(state, blockId, targetId)) {
    return { ok: false, reason: 'cycle', notCompleted: [{ id: blockId, reason: 'refusing to move inside own descendant' }] };
  }

  detach(state, blockId);
  if (position === 'inside') {
    target.children.push(blockId);
  } else {
    const slot = locateSlot(state, targetId);
    const insertAt = slot.index + (position === 'after' ? 1 : 0);
    slot.list.splice(insertAt, 0, blockId);
  }
  assertNoDuplicateBlocks(state);
  return { ok: true, completedIds: [blockId], notCompleted: [] };
}

// Batch type conversion. Block identity (id, text, children, collapsed) is
// preserved and every failure is reported individually instead of aborting.
export function convertBlocks(state, ids, toType) {
	const completedIds = [];
	const notCompleted = [];
	if (!VALID_TYPES.includes(toType)) {
		ids.forEach((id) => notCompleted.push({ id, reason: `unsupported target type ${toType}` }));
		return { ok: false, completedIds, notCompleted };
	}
	const uniqueIds = [...new Set(ids)];
	uniqueIds.forEach((id) => {
		const block = findBlock(state, id);
		if (!block) {
			notCompleted.push({ id, reason: 'block not found' });
			return;
		}
		block.type = toType;
		completedIds.push(id);
	});
	assertNoDuplicateBlocks(state);
	return { ok: completedIds.length > 0, completedIds, notCompleted };
}

export function toggleCollapse(state, id) {
	const block = findBlock(state, id);
	if (!block) {
		return false;
	}
	block.collapsed = !block.collapsed;
	return block.collapsed;
}

// Delete a block. Its entire subtree is moved into the pending area before
// the parent disappears, so nested work is never destroyed silently.
export function deleteBlock(state, id) {
	const block = findBlock(state, id);
	const completedIds = [];
	const notCompleted = [];
	if (!block) {
		return { ok: false, completedIds, notCompleted: [{ id, reason: 'block not found' }] };
	}
	// Snapshot the parent before detach() mutates its children list so the
	// pending copy remembers the subtree it used to own.
	const parentCopy = { ...block, children: [...block.children] };
	const parkSubtree = (nodeId) => {
		const node = findBlock(state, nodeId);
		if (!node) {
			return;
		}
		const parkedCopy = { ...node, children: [...node.children] };
		[...node.children].forEach(parkSubtree);
		detach(state, nodeId);
		state.blocks = state.blocks.filter((b) => b.id !== nodeId);
		state.pending.push(parkedCopy);
		completedIds.push(nodeId);
	};
	[...block.children].forEach(parkSubtree);
	detach(state, id);
	state.blocks = state.blocks.filter((b) => b.id !== id);
	state.pending.push(parentCopy);
	completedIds.push(id);
	assertNoDuplicateBlocks(state);
	return { ok: true, completedIds, notCompleted };
}

// Restore a pending subtree back to root level.
export function restorePending(state, id) {
	const take = (pendingId) => {
		const index = state.pending.findIndex((b) => b.id === pendingId);
		if (index < 0) {
			return null;
		}
		const [block] = state.pending.splice(index, 1);
		return block;
	};
	const root = take(id);
	if (!root) {
		return { ok: false, notCompleted: [{ id, reason: 'pending block not found' }] };
	}
	const restoreRecursive = (block) => {
		state.blocks.push(block);
		block.children.forEach((childId) => {
			const child = take(childId);
			if (child) {
				restoreRecursive(child);
			} else if (findBlock(state, childId)) {
				restoreRecursive(findBlock(state, childId));
			}
		});
	};
	restoreRecursive(root);
	state.order.push(root.id);
	assertNoDuplicateBlocks(state);
	return { ok: true, completedIds: [id], notCompleted: [] };
}

// References are keyed by stable block id, so moves never rewrite them. This
// resolves each reference against the live tree and the pending area.
export function resolveRefs(state) {
	const liveIds = new Set(state.blocks.map((b) => b.id));
	const pendingIds = new Set(state.pending.map((b) => b.id));
	return state.refs.map((ref) => {
	const status = !liveIds.has(ref.from) || !liveIds.has(ref.to)
			? (pendingIds.has(ref.from) || pendingIds.has(ref.to) ? 'pending' : 'broken')
			: 'ok';
		return { ...ref, status };
	});
}

// Filter root-level blocks by text/type. A zero-match result is a normal
// empty state; the caller must not render it as a service error.
export function filterRoots(state, keyword = '', typeFilter = '') {
	const q = keyword.trim().toLowerCase();
	return state.order.filter((id) => {
		const block = findBlock(state, id);
		if (!block) {
			return false;
		}
		if (typeFilter && block.type !== typeFilter) {
			return false;
		}
		if (q && !block.text.toLowerCase().includes(q)) {
			return false;
		}
		return true;
});
}
