// Runtime capability detection. Every unsupported capability degrades to a
// safe behavior instead of failing open: checks become conservative and the
// resulting report records CAPABILITY_DEGRADED findings with provenance.

import { FAILURE_BRANCH, SEVERITY } from './version.js';

function hasSecureCrypto() {
  const c = globalThis.crypto;
  if (!c || typeof c.subtle?.digest !== 'function') return false;
  // Browsers only expose SubtleCrypto in secure contexts; Node always does.
  if (typeof window !== 'undefined' &&
      typeof window.isSecureContext === 'boolean') {
    return window.isSecureContext;
  }
  return true;
}

export function detectCapabilities() {
  const cryptoOk = hasSecureCrypto();
  const directoryPicker = typeof globalThis.showDirectoryPicker === 'function';
  const webkitEntries = typeof globalThis.DataTransfer !== 'undefined' &&
    typeof globalThis.DataTransferItem?.prototype?.webkitGetAsEntry ===
      'function';
  const blobUrls = typeof globalThis.Blob !== 'undefined' &&
    typeof globalThis.URL?.createObjectURL === 'function';
  const downloadAttr = typeof document === 'undefined' ? true :
    typeof document.createElement('a').download === 'string';
  const fileReader = typeof globalThis.FileReader !== 'undefined' ||
    typeof globalThis.Response !== 'undefined';
  const zipStream = blobUrls && downloadAttr;

  return {
    detectedAt: new Date().toISOString(),
    features: {
      sha256: {
        supported: cryptoOk,
        safeDegradation: cryptoOk ? null :
          'use stable legacy fingerprint; block hash-mismatch confidence',
      },
      directoryPicker: {
        supported: directoryPicker || webkitEntries,
        safeDegradation: (directoryPicker || webkitEntries) ? null :
          'fall back to manual multi-file folder input',
      },
      zipDelivery: {
        supported: zipStream,
        safeDegradation: zipStream ? null :
          'disable package download; only validated directory export allowed',
      },
      fileReading: {
        supported: fileReader,
        safeDegradation: fileReader ? null :
          'reject export load instead of guessing file contents',
      },
      fetchApi: {
        supported: typeof globalThis.fetch === 'function',
        safeDegradation: typeof globalThis.fetch === 'function' ? null :
          'disable mock API integration; keep fully offline checks',
      },
    },
  };
}

export function degradedFindings(capabilities) {
  const findings = [];
  for (const [feature, state] of Object.entries(capabilities.features)) {
    if (state.supported) continue;
    findings.push({
      id: `cap-${feature}`,
      category: 'manifest',
      ruleCode: `CAP_${snake(feature).toUpperCase()}`,
      severity: SEVERITY.WARNING,
      failureBranch: FAILURE_BRANCH.CAPABILITY_DEGRADED,
      path: null,
      message: `Capability "${feature}" unsupported; safe degradation applied`,
      detail: {
        feature,
        safeDegradation: state.safeDegradation,
      },
    });
  }
  return findings;
}

function snake(value) {
  return value.replace(/[A-Z]/g, (m) => `_${m.toLowerCase()}`);
}
