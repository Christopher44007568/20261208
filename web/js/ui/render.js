// Pure DOM rendering helpers. All dynamic text passes through escapeHtml to
// keep the validation console safe even when exporting untrusted HTML.

import { CATEGORY, SEVERITY } from '../version.js';

export function escapeHtml(value) {
  return String(value ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export function setStatus(element, message, tone = '') {
  element.textContent = message;
  element.className = `status-line ${tone}`.trim();
}

const FEATURE_LABELS = {
  sha256: 'SHA-256 哈希',
  directoryPicker: '目录选择器',
  zipDelivery: 'ZIP 下载交付',
  fileReading: '文件读取',
  fetchApi: 'Fetch 网络接口',
};

export function renderCapabilities(container, capabilities) {
  container.innerHTML = Object.entries(capabilities.features)
    .map(([feature, state]) => `
      <div class="cap-card">
        <div>${escapeHtml(FEATURE_LABELS[feature] || feature)}</div>
        <span class="badge ${state.supported ? 'supported' : 'degraded'}">
          ${state.supported ? '支持' : '安全降级'}
        </span>
        ${state.supported ? '' :
          `<div class="degradation">${escapeHtml(state.safeDegradation)}</div>`}
      </div>`)
    .join('');
}

const CATEGORY_TITLES = {
  [CATEGORY.RESOURCE_PATHS]: '资源路径',
  [CATEGORY.LINK_TARGETS]: '链接目标',
  [CATEGORY.SCRIPT_RESIDUE]: '脚本残留',
  [CATEGORY.MANIFEST]: '下载清单',
};

export function renderFindings(container, report) {
  if (!report) {
    container.innerHTML = '<p class="status-line">尚无校验结果。</p>';
    return;
  }
  if (!report.findings.length) {
    container.innerHTML =
      '<p class="status-line ok">未发现任何策略问题，清单闸门可通过。</p>';
    return;
  }
  const groups = new Map();
  for (const finding of report.findings) {
    if (!groups.has(finding.category)) groups.set(finding.category, []);
    groups.get(finding.category).push(finding);
  }
  container.innerHTML = [...groups.entries()].map(([category, items]) => `
    <div class="finding-group">
      <header>${escapeHtml(CATEGORY_TITLES[category] || category)}
        <span class="branch-code">(${items.length})</span>
      </header>
      ${items.map(renderFinding).join('')}
    </div>`).join('');
}

function renderFinding(finding) {
  return `
    <div class="finding-row">
      <span class="severity ${escapeHtml(finding.severity)}">
        ${escapeHtml(severityLabel(finding.severity))}
      </span>
      <strong>${escapeHtml(finding.ruleCode)}</strong>
      <span class="branch-code">[${escapeHtml(finding.failureBranch)}]</span>
      ${finding.fixable ? '<span class="badge supported">可自动修复</span>' : ''}
      <div>${escapeHtml(finding.message)}</div>
      ${finding.path ?
        `<div class="path-code">${escapeHtml(finding.path)}</div>` : ''}
    </div>`;
}

function severityLabel(severity) {
  if (severity === SEVERITY.ERROR) return '错误';
  if (severity === SEVERITY.WARNING) return '警告';
  return '信息';
}

export function renderSummary(container, report) {
  if (!report) {
    container.innerHTML = '';
    return;
  }
  const tiles = [
    ['文件总数', report.summary.totalFiles, 'info'],
    ['错误', report.summary.errors, 'error'],
    ['警告', report.summary.warnings, 'warn'],
    ['状态', report.status === 'passed' ? '通过' : '未通过',
      report.status === 'passed' ? 'ok' : 'error'],
  ];
  container.innerHTML = tiles.map(([label, value, tone]) => `
    <div class="summary-tile ${tone}">
      <div class="num">${escapeHtml(value)}</div>
      <div>${escapeHtml(label)}</div>
    </div>`).join('');
}

export function renderProvenance(container, report) {
  if (!report) {
    container.textContent = '尚未生成报告。';
    return;
  }
  const view = {
    reportId: report.reportId,
    schema: report.schema,
    engineVersion: report.engineVersion,
    mode: report.mode,
    provenance: report.provenance,
    revalidation: report.revalidation || null,
  };
  container.textContent = JSON.stringify(view, null, 2);
}
