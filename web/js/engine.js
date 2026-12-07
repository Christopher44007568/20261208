// Policy engine: runs the four check categories, assembles versioned reports,
// and supports incremental revalidation where only affected files (plus the
// categories that depend on them) are re-scanned and merged.

import { detectCapabilities, degradedFindings } from './capabilities.js';
import {
  checkLinkTargets,
  checkManifest,
  checkResourcePaths,
  checkScriptResidue,
  verifyManifestHashes,
} from './rules.js';
import { sha256 } from './hash.js';
import { htmlPaths, cssPaths, jsPaths, listPaths } from './tree.js';
import {
  CATEGORY,
  ENGINE_VERSION,
  REPORT_SCHEMA,
  SEVERITY,
} from './version.js';

const CATEGORY_RUNNERS = {
  [CATEGORY.RESOURCE_PATHS]: (tree) => checkResourcePaths(tree),
  [CATEGORY.LINK_TARGETS]: (tree) => checkLinkTargets(tree),
  [CATEGORY.SCRIPT_RESIDUE]: (tree) => checkScriptResidue(tree),
  [CATEGORY.MANIFEST]: (tree, caps) => checkManifest(tree, caps),
};

export async function runFullValidation(tree, options = {}) {
  const capabilities = options.capabilities || detectCapabilities();
  const hasher = options.hasher || sha256;
  const findings = [];
  for (const runner of Object.values(CATEGORY_RUNNERS)) {
    findings.push(...runner(tree, capabilities));
  }
  findings.push(...(await verifyManifestHashes(tree, hasher)));
  findings.push(...degradedFindings(capabilities));
  return assembleReport(tree, findings, capabilities, {
    mode: 'full',
    source: options.source || defaultSource(),
  });
}

// revalidate reruns only the categories touched by changedPaths. Manifest
// checks always run because any file change invalidates parity. Findings from
// untouched categories are preserved through the merge.
export async function revalidate(previousReport, tree, changedPaths,
  options = {}) {
  const capabilities = previousReport.capabilities ||
    options.capabilities || detectCapabilities();
  const hasher = options.hasher || sha256;
  const affectedCategories = categoriesForPaths(changedPaths);
  affectedCategories.add(CATEGORY.MANIFEST);

  const fresh = [];
  for (const category of affectedCategories) {
    fresh.push(...CATEGORY_RUNNERS[category](tree, capabilities));
  }
  fresh.push(...(await verifyManifestHashes(tree, hasher)));

  const retained = previousReport.findings.filter(
    (finding) => !affectedCategories.has(finding.category));
  const retainedDegraded = previousReport.findings.filter(
    (finding) => finding.failureBranch === 'capability-degraded' &&
      !fresh.some((f) => f.id === finding.id &&
        f.failureBranch === 'capability-degraded'));
  const merged = mergeFindings([
    ...retained,
    ...fresh,
    ...degradedFindings(capabilities).filter((d) =>
      !retainedDegraded.some((r) => r.detail.feature === d.detail.feature)),
  ]);

  const report = assembleReport(tree, merged, capabilities, {
    mode: 'incremental',
    source: options.source || previousReport.provenance?.source ||
      defaultSource(),
  });
  report.revalidation = {
    changedPaths: [...changedPaths].sort(),
    rerunCategories: [...affectedCategories].sort(),
    previousReportId: previousReport.reportId,
  };
  report.provenance = rebirthProvenance(previousReport, report, changedPaths);
  return report;
}

function categoriesForPaths(paths) {
  const html = new Set(htmlPaths({ files: mapOf(paths) }));
  const css = new Set(cssPaths({ files: mapOf(paths) }));
  const js = new Set(jsPaths({ files: mapOf(paths) }));
  const categories = new Set();
  for (const path of paths) {
    if (html.has(path) || css.has(path)) {
      categories.add(CATEGORY.RESOURCE_PATHS);
      categories.add(CATEGORY.LINK_TARGETS);
    }
    if (html.has(path) || js.has(path)) {
      categories.add(CATEGORY.SCRIPT_RESIDUE);
    }
  }
  return categories;
}

function mapOf(paths) {
  return new Map(paths.map((path) => [path, { path, bytes: new Uint8Array() }]));
}

function mergeFindings(findings) {
  const seen = new Set();
  const out = [];
  for (const finding of findings) {
    const key = `${finding.category}|${finding.failureBranch}|${finding.path}|${finding.message}`;
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(finding);
  }
  return out;
}

function assembleReport(tree, findings, capabilities, context) {
  const errors = findings.filter((f) => f.severity === SEVERITY.ERROR);
  const warnings = findings.filter((f) => f.severity === SEVERITY.WARNING);
  return {
    reportId: `rpt-${Date.now().toString(36)}-${Math.random()
      .toString(36).slice(2, 8)}`,
    schema: REPORT_SCHEMA,
    engineVersion: ENGINE_VERSION,
    generatedAt: new Date().toISOString(),
    mode: context.mode,
    status: errors.length ? 'failed' : 'passed',
    summary: {
      totalFiles: listPaths(tree).length,
      errors: errors.length,
      warnings: warnings.length,
      infos: findings.filter((f) => f.severity === SEVERITY.INFO).length,
    },
    capabilities,
    findings: sortFindings(findings),
    provenance: {
      source: context.source,
      engineVersion: ENGINE_VERSION,
      reportSchema: REPORT_SCHEMA,
      failureBranches: [...new Set(findings.map((f) => f.failureBranch))],
    },
  };
}

function rebirthProvenance(previous, next, changedPaths) {
  const base = previous.provenance || {};
  return {
    ...base,
    source: base.source || defaultSource(),
    engineVersion: ENGINE_VERSION,
    reportSchema: REPORT_SCHEMA,
    revalidatedAt: next.generatedAt,
    revalidationChangedPaths: [...changedPaths].sort(),
    failureBranches: [...new Set(next.findings.map((f) => f.failureBranch))],
  };
}

function sortFindings(findings) {
  const rank = { [SEVERITY.ERROR]: 0, [SEVERITY.WARNING]: 1,
    [SEVERITY.INFO]: 2 };
  return [...findings].sort((a, b) =>
    (rank[a.severity] - rank[b.severity]) ||
    String(a.path).localeCompare(String(b.path)) ||
    a.ruleCode.localeCompare(b.ruleCode));
}

export function defaultSource() {
  return {
    type: 'live-validation',
    origin: typeof location !== 'undefined' ? location.href : 'node-runtime',
    capturedAt: new Date().toISOString(),
  };
}
