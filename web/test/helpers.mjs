// Node-side test helpers: load a fixture directory into an engine tree.

import { readdir, readFile } from 'node:fs/promises';
import { join, relative } from 'node:path';
import { addFile, createTree } from '../js/tree.js';

export async function loadTreeFromFs(rootDir) {
  const tree = createTree({ rootName: rootDir.split('/').pop() });
  await walk(rootDir, rootDir, tree);
  return tree;
}

async function walk(base, current, tree) {
  const entries = await readdir(current, { withFileTypes: true });
  for (const entry of entries) {
    const absolute = join(current, entry.name);
    if (entry.isDirectory()) {
      await walk(base, absolute, tree);
    } else {
      const path = relative(base, absolute).replace(/\\/g, '/');
      addFile(tree, path, new Uint8Array(await readFile(absolute)));
    }
  }
}

export function findingBranches(report) {
  return report.findings.map((finding) => finding.failureBranch);
}

export function findingsByBranch(report, branch) {
  return report.findings.filter((finding) => finding.failureBranch === branch);
}
