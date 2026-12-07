// In-memory representation of an offline export directory.

export const MANIFEST_NAME = 'export-manifest.json';

// createTree returns an empty normalized tree descriptor.
export function createTree(meta = {}) {
  return {
    rootName: meta.rootName || 'export',
    files: new Map(),
  };
}

export function addFile(tree, path, content) {
  const normalized = normalizeKey(path);
  tree.files.set(normalized, {
    path: normalized,
    bytes: content instanceof Uint8Array ? content :
      new TextEncoder().encode(String(content)),
  });
  return normalized;
}

export function removeFile(tree, path) {
  tree.files.delete(normalizeKey(path));
}

export function getFile(tree, path) {
  return tree.files.get(normalizeKey(path)) || null;
}

export function listPaths(tree) {
  return Array.from(tree.files.keys()).sort();
}

export function decodeText(file) {
  return new TextDecoder().decode(file.bytes);
}

export function cloneTree(tree) {
  const copy = createTree({ rootName: tree.rootName });
  for (const [path, file] of tree.files) {
    copy.files.set(path, { path, bytes: new Uint8Array(file.bytes) });
  }
  return copy;
}

export function normalizeKey(path) {
  return String(path).replace(/^\/+/, '').replace(/\\/g, '/')
    .split('/').filter(Boolean).join('/');
}

export function readManifest(tree) {
  const file = getFile(tree, MANIFEST_NAME);
  if (!file) return null;
  try {
    return JSON.parse(decodeText(file));
  } catch {
    return { __parseError: true };
  }
}

export function pathsByExtension(tree, extensions) {
  const wanted = new Set(extensions.map((ext) => ext.toLowerCase()));
  const matches = [];
  for (const path of tree.files.keys()) {
    const dot = path.lastIndexOf('.');
    if (dot < 0) continue;
    if (wanted.has(path.slice(dot).toLowerCase())) matches.push(path);
  }
  return matches.sort();
}

export function htmlPaths(tree) {
  return pathsByExtension(tree, ['.html', '.htm']);
}

export function cssPaths(tree) {
  return pathsByExtension(tree, ['.css']);
}

export function jsPaths(tree) {
  return pathsByExtension(tree, ['.js', '.mjs']);
}
