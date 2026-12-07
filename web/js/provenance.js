// Provenance envelopes and legacy import/replay. Every report — live, imported
// or replayed — carries source, engine version and the failure branches that
// fired. Legacy "offline HTML export policy" results are migrated onto the
// current schema without losing their original origin information.

import {
  CATEGORY,
  ENGINE_VERSION,
  FAILURE_BRANCH,
  LEGACY_REPORT_SCHEMAS,
  REPORT_SCHEMA,
  SEVERITY,
} from './version.js';

const LEGACY_BRANCH_MAP = {
  missing_file: FAILURE_BRANCH.MISSING_LOCAL_TARGET,
  absolute_path: FAILURE_BRANCH.ROOT_ABSOLUTE_REFERENCE,
  path_traversal: FAILURE_BRANCH.PATH_ESCAPES_ROOT,
  protocol_relative: FAILURE_BRANCH.PROTOCOL_RELATIVE,
  external_url: FAILURE_BRANCH.EXTERNAL_RESOURCE,
  javascript_href: FAILURE_BRANCH.SCRIPT_URI,
  inline_event: FAILURE_BRANCH.INLINE_HANDLER,
  inline_script: FAILURE_BRANCH.INLINE_SCRIPT,
  eval_usage: FAILURE_BRANCH.EVAL_LIKE,
  script_file: FAILURE_BRANCH.LOCAL_SCRIPT_FILE,
  no_manifest: FAILURE_BRANCH.MANIFEST_MISSING,
  bad_manifest: FAILURE_BRANCH.MANIFEST_PARSE_ERROR,
  manifest_extra: FAILURE_BRANCH.MANIFEST_ENTRY_MISSING,
  manifest_missing_entry: FAILURE_BRANCH.MANIFEST_UNLISTED_FILE,
  hash_mismatch: FAILURE_BRANCH.HASH_MISMATCH,
};

const LEGACY_CATEGORY_MAP = {
  resources: CATEGORY.RESOURCE_PATHS,
  links: CATEGORY.LINK_TARGETS,
  scripts: CATEGORY.SCRIPT_RESIDUE,
  manifest: CATEGORY.MANIFEST,
};

function isLegacyEnvelope(payload) {
  if (payload && LEGACY_REPORT_SCHEMAS.includes(payload.schema)) return true;
  return Boolean(payload && payload.format &&
    LEGACY_REPORT_SCHEMAS.includes(payload.format));
}

// importLegacyResult accepts an old validation result (object or JSON text)
// and returns a current-schema report that preserves origin, original format
// version and the legacy failure branch names.
export function importLegacyResult(input, importMeta = {}) {
  const payload = typeof input === 'string' ? JSON.parse(input) : input;
  if (!isLegacyEnvelope(payload)) {
    const err = new Error('unrecognized legacy report schema');
    err.code = 'UNKNOWN_SCHEMA';
    throw err;
  }

  const originalFormat = payload.schema || payload.format;
  const legacyItems = payload.items || payload.findings || payload.results || [];
  const findings = legacyItems.map((item, index) =>
    migrateFinding(item, index, originalFormat));

  const errors = findings.filter((f) => f.severity === SEVERITY.ERROR);
  const report = {
    reportId: `imported-${Date.now().toString(36)}-${Math.random()
      .toString(36).slice(2, 8)}`,
    schema: REPORT_SCHEMA,
    engineVersion: ENGINE_VERSION,
    generatedAt: new Date().toISOString(),
    mode: 'legacy-import',
    status: errors.length ? 'failed' : 'passed',
    summary: summarize(findings),
    capabilities: payload.capabilities || { features: {} },
    findings,
    provenance: {
      source: {
        type: 'legacy-import',
        origin: importMeta.origin || payload.source || 'unknown',
        capturedAt: payload.generatedAt || payload.timestamp || null,
        importedAt: new Date().toISOString(),
        originalFormat,
      },
      engineVersion: ENGINE_VERSION,
      reportSchema: REPORT_SCHEMA,
      legacyFormat: originalFormat,
      originVersion: payload.version || payload.engineVersion || 'unknown',
      failureBranches: [...new Set(findings.map((f) => f.failureBranch))],
    },
  };
  return report;
}

function migrateFinding(item, index, originalFormat) {
  const legacyBranch = item.branch || item.rule || item.code || 'unknown';
  const failureBranch = LEGACY_BRANCH_MAP[legacyBranch] ||
    FAILURE_BRANCH.LEGACY_UNKNOWN;
  const category = LEGACY_CATEGORY_MAP[item.category] ||
    categoryForBranch(failureBranch);
  return {
    id: `legacy-${index}-${failureBranch}`,
    category,
    ruleCode: item.ruleCode || `LEGACY_${snake(legacyBranch).toUpperCase()}`,
    severity: migrateSeverity(item.severity || item.level),
    failureBranch,
    path: item.path || item.file || null,
    message: item.message || item.detail ||
      `migrated legacy finding (${legacyBranch})`,
    detail: {
      legacy: true,
      legacyBranch,
      originalFormat,
      originalDetail: item.detail ?? null,
    },
    fixable: Boolean(item.fixable),
  };
}

function migrateSeverity(value) {
  if (value === 'warn') return SEVERITY.WARNING;
  if (value === 'info' || value === 'notice') return SEVERITY.INFO;
  if (value === 'error' || value === 'fatal' || !value) return SEVERITY.ERROR;
  return SEVERITY.ERROR;
}

function categoryForBranch(branch) {
  if (branch.startsWith('manifest') || branch === FAILURE_BRANCH.HASH_MISMATCH ||
      branch === FAILURE_BRANCH.HASH_DEGRADED) {
    return CATEGORY.MANIFEST;
  }
  if (branch.includes('script') || branch === FAILURE_BRANCH.EVAL_LIKE ||
      branch === FAILURE_BRANCH.INLINE_HANDLER) {
    return CATEGORY.SCRIPT_RESIDUE;
  }
  if (branch === FAILURE_BRANCH.SCRIPT_URI) return CATEGORY.LINK_TARGETS;
  return CATEGORY.RESOURCE_PATHS;
}

function summarize(findings) {
  return {
    totalFiles: 0,
    errors: findings.filter((f) => f.severity === SEVERITY.ERROR).length,
    warnings: findings.filter((f) => f.severity === SEVERITY.WARNING).length,
    infos: findings.filter((f) => f.severity === SEVERITY.INFO).length,
  };
}

// replayResult re-processes an already-imported report. It never rescans files
// (the original tree may be unavailable); it re-validates provenance and
// produces a replay envelope with source, version and failure branches.
export function replayResult(report, replayMeta = {}) {
  if (!report || report.schema !== REPORT_SCHEMA) {
    const err = new Error('only current-schema reports can be replayed');
    err.code = 'UNREPLAYABLE';
    throw err;
  }
  const findings = report.findings.map((finding) => ({
    ...finding,
    detail: { ...finding.detail, replayed: true },
  }));
  return {
    ...report,
    reportId: `replay-${Date.now().toString(36)}-${Math.random()
      .toString(36).slice(2, 8)}`,
    generatedAt: new Date().toISOString(),
    mode: 'replay',
    summary: summarize(findings),
    findings,
    provenance: {
      ...report.provenance,
      source: {
        ...(report.provenance?.source || {}),
        type: 'replay',
        replayedFrom: report.reportId,
        replayedAt: new Date().toISOString(),
        replayReason: replayMeta.reason || 'manual-replay',
      },
      engineVersion: ENGINE_VERSION,
      reportSchema: REPORT_SCHEMA,
      originVersion: report.provenance?.originVersion ||
        report.engineVersion,
      failureBranches: [...new Set(findings.map((f) => f.failureBranch))],
    },
  };
}

function snake(value) {
  return String(value).replace(/-/g, '_');
}
