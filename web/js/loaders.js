// Browser-side loaders for an export directory tree. The preferred path is the
// File System Access API; when unavailable it safely degrades to a folder
// input via webkit entries, then to manual multi-file selection.

import { addFile, createTree } from './tree.js';

export async function loadFromDirectoryHandle(handle) {
  const tree = createTree({ rootName: handle.name });
  for await (const entry of walkHandle(handle)) {
    addFile(tree, entry.path, entry.bytes);
  }
  return tree;
}

async function* walkHandle(handle, prefix = '') {
  for await (const [name, child] of handle.entries()) {
    const path = prefix ? `${prefix}/${name}` : name;
    if (child.kind === 'file') {
      const file = await child.getFile();
      yield { path, bytes: new Uint8Array(await file.arrayBuffer()) };
    } else if (child.kind === 'directory') {
      yield* walkHandle(child, path);
    }
  }
}

export async function loadFromDataTransfer(dataTransfer) {
  const items = Array.from(dataTransfer.items || []);
  const entries = items
    .map((item) => (item.webkitGetAsEntry ? item.webkitGetAsEntry() : null))
    .filter(Boolean);
  if (!entries.length) {
    const err = new Error('drop contains no readable folder entries');
    err.code = 'UNSUPPORTED_DROP';
    throw err;
  }
  const rootName = entries[0]?.name || 'dropped-export';
  const tree = createTree({ rootName });
  for (const entry of entries) {
    await readEntry(entry, entry.isDirectory ? '' : entry.name, tree);
  }
  return tree;
}

async function readEntry(entry, path, tree) {
  if (entry.isFile) {
    const file = await new Promise((resolve, reject) =>
      entry.file(resolve, reject));
    addFile(tree, path, new Uint8Array(await file.arrayBuffer()));
    return;
  }
  const reader = entry.createReader();
  const children = await new Promise((resolve, reject) =>
    reader.readEntries(resolve, reject));
  for (const child of children) {
    await readEntry(child, path ? `${path}/${child.name}` : child.name, tree);
  }
}

// loadFromFileInput handles <input type="file" webkitdirectory> and plain
// multi-file inputs whose files carry relative paths.
export async function loadFromFileInput(fileList) {
  const files = Array.from(fileList || []);
  if (!files.length) {
    const err = new Error('no files selected');
    err.code = 'EMPTY_SELECTION';
    throw err;
  }
  const rootName = rootFromFile(files[0]) || 'selected-export';
  const tree = createTree({ rootName });
  for (const file of files) {
    const relative = file.webkitRelativePath || file.name;
    const path = stripRoot(relative);
    addFile(tree, path, new Uint8Array(await file.arrayBuffer()));
  }
  return tree;
}

function rootFromFile(file) {
  const relative = file.webkitRelativePath || '';
  return relative.includes('/') ? relative.split('/')[0] : null;
}

function stripRoot(relative) {
  const parts = relative.split('/');
  return parts.length > 1 ? parts.slice(1).join('/') : relative;
}
