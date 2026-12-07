// Single source of truth for engine/report schema versioning. Provenance
// envelopes carry this value so legacy imports can be migrated deterministically.

export const ENGINE_VERSION = '1.0.0';
export const REPORT_SCHEMA = 'exportguard-report/1';
export const LEGACY_REPORT_SCHEMAS = [
  'offline-export-policy/0',
  'offline-export-policy/0.9',
];

// categoryCodes maps stable rule categories to machine identifiers.
export const CATEGORY = Object.freeze({
  RESOURCE_PATHS: 'resource-paths',
  LINK_TARGETS: 'link-targets',
  SCRIPT_RESIDUE: 'script-residue',
  MANIFEST: 'manifest',
});

export const SEVERITY = Object.freeze({
  ERROR: 'error',
  WARNING: 'warning',
  INFO: 'info',
});

// FAILURE_BRANCH names the exact diagnostic branch each finding came from.
// Legacy imports are mapped onto these branches during migration.
export const FAILURE_BRANCH = Object.freeze({
  MISSING_LOCAL_TARGET: 'missing-local-target',
  ROOT_ABSOLUTE_REFERENCE: 'root-absolute-reference',
  PATH_ESCAPES_ROOT: 'path-escapes-root',
  PROTOCOL_RELATIVE: 'protocol-relative-reference',
  EXTERNAL_RESOURCE: 'external-resource-reference',
  SCRIPT_URI: 'script-uri-reference',
  INLINE_HANDLER: 'inline-event-handler',
  INLINE_SCRIPT: 'inline-script-block',
  EVAL_LIKE: 'eval-like-call',
  LOCAL_SCRIPT_FILE: 'local-script-file',
  MANIFEST_MISSING: 'manifest-missing',
  MANIFEST_PARSE_ERROR: 'manifest-parse-error',
  MANIFEST_ENTRY_MISSING: 'manifest-entry-missing-on-disk',
  MANIFEST_UNLISTED_FILE: 'manifest-unlisted-file',
  HASH_MISMATCH: 'manifest-hash-mismatch',
  HASH_DEGRADED: 'hash-algorithm-degraded',
  CAPABILITY_DEGRADED: 'capability-degraded',
  LEGACY_UNKNOWN: 'legacy-unmapped-finding',
  REFERENCE_OK: 'reference-ok',
});
