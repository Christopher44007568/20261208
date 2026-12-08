import { findNode } from './path-utils.js';

export function removeNode(root, nodeId) {
  const found = findNode(root, nodeId);
  if (!found || !found.parent || found.parent.kind !== 'group') return null;
  const index = found.index;
  if (index < 0 || index >= found.parent.children.length) return null;
  const [removed] = found.parent.children.splice(index, 1);
  return { node: removed, parent: found.parent, index, path: found.path };
}

export function isNodeDescendant(root, ancestorId, candidateId) {
  const ancestor = findNode(root, ancestorId)?.node;
  if (!ancestor || ancestor.kind !== 'group') return false;
  return Boolean(findNode(ancestor, candidateId));
}

export function moveNode(root, draggedId, targetId, position = 'after') {
  if (!draggedId || !targetId || draggedId === targetId) return { ok: false, reason: 'same-node' };
  if (isNodeDescendant(root, draggedId, targetId)) {
    return { ok: false, reason: 'descendant-drop' };
  }

  const removed = removeNode(root, draggedId);
  if (!removed) return { ok: false, reason: 'missing-dragged' };

  if (position === 'inside') {
    const target = findNode(root, targetId);
    if (!target?.node || target.node.kind !== 'group') {
      root.children.push(removed.node);
      return { ok: true, position: 'root' };
    }
    target.node.children.push(removed.node);
    return { ok: true, position: 'inside', targetPath: target.path };
  }

  const target = findNode(root, targetId);
  if (!target) {
    root.children.push(removed.node);
    return { ok: true, position: 'root' };
  }

  const parent = target.parent;
  if (!parent || parent.kind !== 'group') {
    root.children.push(removed.node);
    return { ok: true, position: 'root' };
  }
  const insertIndex = position === 'before' ? target.index : target.index + 1;
  parent.children.splice(insertIndex, 0, removed.node);
  return { ok: true, position, targetPath: target.path, index: insertIndex };
}

export function moveNodeWithinParent(root, nodeId, direction) {
  const found = findNode(root, nodeId);
  if (!found?.parent || found.parent.kind !== 'group') return { ok: false, reason: 'root-node' };
  const children = found.parent.children;
  const nextIndex = direction === 'up' ? found.index - 1 : found.index + 1;
  if (nextIndex < 0 || nextIndex >= children.length) return { ok: false, reason: 'boundary' };
  const [node] = children.splice(found.index, 1);
  children.splice(nextIndex, 0, node);
  return { ok: true, index: nextIndex };
}
