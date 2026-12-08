export function formatPath(segments) {
  return segments.map((segment, index) => {
    if (index === 0) return segment;
    if (segment.startsWith('children[')) return `.${segment}`;
    return `.${segment}`;
  }).join('');
}

export function findNode(root, targetId) {
  let result = null;

  const walk = (node, parent, index, segments, ancestors) => {
    if (result) return;
    const pathSegments = [...segments, node.id === root?.id && segments.length === 0 ? 'root' : `node:${node.id}`];
    const path = formatPath(['root', ...segments]);
    if (node.id === targetId) {
      result = { node, parent, index, path, segments: [...segments], ancestors: [...ancestors, node] };
      return;
    }
    if (node.kind === 'group') {
      node.children.forEach((child, childIndex) => {
        walk(child, node, childIndex, [...segments, `children[${childIndex}]`], [...ancestors, node]);
      });
    }
  };

  walk(root, null, -1, [], []);
  return result;
}

export function walkNodes(root, visitor) {
  const walk = (node, parent, index, segments, depth, ancestors) => {
    const path = formatPath(['root', ...segments]);
    visitor(node, { parent, index, path, segments: [...segments], depth, ancestors: [...ancestors, node] });
    if (node.kind === 'group') {
      node.children.forEach((child, childIndex) => {
        walk(child, node, childIndex, [...segments, `children[${childIndex}]`], depth + 1, [...ancestors, node]);
      });
    }
  };
  walk(root, null, -1, [], 0, []);
}

export function collectGroups(root) {
  const groups = new Map();
  walkNodes(root, (node, context) => {
    if (node.kind === 'group') groups.set(node.id, { node, ...context });
  });
  return groups;
}

export function countNodes(root) {
  let total = 0;
  let groups = 0;
  let conditions = 0;
  let references = 0;
  walkNodes(root, (node) => {
    total += 1;
    if (node.kind === 'group') groups += 1;
    if (node.kind === 'condition') conditions += 1;
    if (node.kind === 'reference') references += 1;
  });
  return { total, groups, conditions, references };
}

export function isSameNodePosition(a, b) {
  return Boolean(a && b && a.node?.id === b.node?.id && a.path === b.path);
}
