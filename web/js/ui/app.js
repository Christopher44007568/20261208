// Main console controller. Orchestrates loading, validation, fixing,
// incremental revalidation, provenance import/replay, gated export and the
// local Go mock API test panel.

import { detectCapabilities } from '../capabilities.js';
import {
  loadFromDirectoryHandle,
  loadFromFileInput,
} from '../loaders.js';
import { createTree, addFile } from '../tree.js';
import { runFullValidation, revalidate } from '../engine.js';
import { applyFixes } from '../fixers.js';
import { importLegacyResult, replayResult } from '../provenance.js';
import {
  ExportGateError,
  deliverToBrowser,
  deliverToDirectory,
  preparePackage,
} from '../exporter.js';
import {
  configureScenario,
  createDownloader,
} from '../downloader.js';
import {
  renderCapabilities,
  renderFindings,
  renderProvenance,
  renderSummary,
  setStatus,
} from './render.js';
import { SEVERITY } from '../version.js';

const state = {
  capabilities: detectCapabilities(),
  tree: null,
  report: null,
  lastPackage: null,
  fixInProgress: false,
};

const $ = (id) => document.getElementById(id);
const elements = {
  loadStatus: $('load-status'),
  capabilityCards: $('capability-cards'),
  reportSummary: $('report-summary'),
  reportStatus: $('report-status'),
  findingsGroups: $('findings-groups'),
  fixStatus: $('fix-status'),
  provenanceView: $('provenance-view'),
  exportStatus: $('export-status'),
  mockOutput: $('mock-output'),
};

function init() {
  renderCapabilities(elements.capabilityCards, state.capabilities);
  wireLoaders();
  wireValidation();
  wireFixFlow();
  wireProvenance();
  wireExport();
  wireMockPanel();
  refreshButtons();
}

function refreshButtons() {
  const hasTree = Boolean(state.tree);
  const hasReport = Boolean(state.report);
  const hasErrors = hasReport && state.report.findings.some(
    (f) => f.severity === SEVERITY.ERROR);
  $('btn-validate').disabled = !hasTree;
  $('btn-revalidate').disabled = !hasReport;
  $('btn-fix').disabled = !hasReport ||
    !state.report.findings.some((f) => f.fixable);
  $('btn-cancel-fix').disabled = !state.fixInProgress && !hasErrors;
  $('btn-replay').disabled = !hasReport;
  const canZip = state.capabilities.features.zipDelivery.supported;
  $('btn-export-zip').disabled = !hasReport || hasErrors || !canZip;
  $('btn-export-dir').disabled = !hasReport || hasErrors;
}

function wireLoaders() {
  $('btn-pick-dir').addEventListener('click', async () => {
    if (typeof globalThis.showDirectoryHandle !== 'function') {
      setStatus(elements.loadStatus,
        '目录选择器不可用：请改用文件夹输入（安全降级）。', 'warn');
      $('folder-input').hidden = false;
      return;
    }
    try {
      const handle = await globalThis.showDirectoryPicker();
      state.tree = await loadFromDirectoryHandle(handle);
      onTreeLoaded(`已加载目录 ${handle.name}`);
    } catch (err) {
      setStatus(elements.loadStatus, `加载失败：${err.message}`, 'error');
    }
  });

  $('btn-folder-input').addEventListener('click', () =>
    $('folder-input').click());
  $('folder-input').addEventListener('change', async (event) => {
    try {
      state.tree = await loadFromFileInput(event.target.files);
      onTreeLoaded('已通过文件夹输入加载（降级路径）');
    } catch (err) {
      setStatus(elements.loadStatus, `加载失败：${err.message}`, 'error');
    }
  });

  $('btn-sample').addEventListener('click', () =>
    loadFixture('sample'));
  $('btn-clean').addEventListener('click', () =>
    loadFixture('clean'));
}

async function loadFixture(kind) {
  try {
    const base = kind === 'sample'
      ? '../testdata/sample-export'
      : '../testdata/clean-export';
    const listing = await (
      await fetch(`../web/fixtures/${kind}.json`)).json();
    const tree = createTree({ rootName: kind });
    for (const path of listing.files) {
      const response = await fetch(`${base}/${path}`);
      addFile(tree, path, new Uint8Array(await response.arrayBuffer()));
    }
    state.tree = tree;
    setStatus(elements.loadStatus,
      `已载入 ${kind} 夹具，共 ${listing.files.length} 个文件`, 'ok');
    state.report = null;
    renderFindings(elements.findingsGroups, null);
    renderSummary(elements.reportSummary, null);
    renderProvenance(elements.provenanceView, null);
    refreshButtons();
  } catch (err) {
    setStatus(elements.loadStatus, `夹具加载失败：${err.message}`, 'error');
  }
}

function onTreeLoaded(message) {
  setStatus(elements.loadStatus, message, 'ok');
  state.report = null;
  state.lastPackage = null;
  renderFindings(elements.findingsGroups, null);
  renderSummary(elements.reportSummary, null);
  renderProvenance(elements.provenanceView, null);
  setStatus(elements.exportStatus, '');
  refreshButtons();
}

function wireValidation() {
  $('btn-validate').addEventListener('click', async () => {
    try {
      state.report = await runFullValidation(state.tree, {
        capabilities: state.capabilities,
      });
      renderReport();
      setStatus(elements.reportStatus,
        state.report.status === 'passed'
          ? '全量校验通过，可进入导出闸门。'
          : '全量校验发现阻断项，必须先修正或取消。',
        state.report.status === 'passed' ? 'ok' : 'error');
    } catch (err) {
      setStatus(elements.reportStatus, `校验失败：${err.message}`, 'error');
    }
  });
}

function renderReport() {
  renderSummary(elements.reportSummary, state.report);
  renderFindings(elements.findingsGroups, state.report);
  renderProvenance(elements.provenanceView, state.report);
  refreshButtons();
}

function wireFixFlow() {
  $('btn-fix').addEventListener('click', async () => {
    if (!state.report) return;
    state.fixInProgress = true;
    refreshButtons();
    setStatus(elements.fixStatus, '正在生成不可变修复树……', 'warn');
    try {
      const fixable = state.report.findings.filter((f) => f.fixable);
      const result = await applyFixes(state.tree, fixable, {
        capabilities: state.capabilities,
      });
      const nextReport = await revalidate(
        state.report, result.tree, result.affectedPaths, {
          capabilities: state.capabilities,
        });
      // Only swap state after revalidation succeeds: a failure here leaves the
      // original tree and report untouched, so no partial export can exist.
      state.tree = result.tree;
      state.report = nextReport;
      state.lastPackage = null;
      renderReport();
      const remaining = nextReport.findings.filter(
        (f) => f.severity === SEVERITY.ERROR).length;
      setStatus(elements.fixStatus,
        `修复完成：重验 ${result.affectedPaths.length} 个受影响文件，` +
        `剩余错误 ${remaining} 项；跳过 ${result.skipped.length} 项。`,
        remaining ? 'warn' : 'ok');
    } catch (err) {
      setStatus(elements.fixStatus,
        `修复已回滚，未生成任何部分包：${err.message}`, 'error');
    } finally {
      state.fixInProgress = false;
      refreshButtons();
    }
  });

  $('btn-cancel-fix').addEventListener('click', () => {
    state.fixInProgress = false;
    state.lastPackage = null;
    setStatus(elements.fixStatus,
      '用户取消修正：导出流程终止，不会生成部分导出包。', 'warn');
    setStatus(elements.exportStatus,
      '导出已被取消，必须重新通过校验才能导出。', 'warn');
    refreshButtons();
  });

  $('btn-revalidate').addEventListener('click', async () => {
    if (!state.tree || !state.report) return;
    try {
      const changed = collectChangedPaths();
      state.report = await revalidate(
        state.report, state.tree, changed, {
          capabilities: state.capabilities,
        });
      renderReport();
      setStatus(elements.fixStatus,
        `增量重验完成，仅检查：${[...changed].join(', ')}`, 'ok');
    } catch (err) {
      setStatus(elements.fixStatus, `增量重验失败：${err.message}`, 'error');
    }
  });
}

// In the browser console manual edits are not in-place; the manifest plus any
// file touched by the last fix run are the conservative revalidation scope.
function collectChangedPaths() {
  const changed = new Set(['export-manifest.json']);
  if (state.report.revalidation?.changedPaths) {
    for (const path of state.report.revalidation.changedPaths) {
      changed.add(path);
    }
  }
  return changed;
}

function wireProvenance() {
  $('btn-import-legacy').addEventListener('click', () =>
    $('legacy-file').click());
  $('legacy-file').addEventListener('change', async (event) => {
    const file = event.target.files?.[0];
    if (!file) return;
    try {
      const text = await file.text();
      state.report = importLegacyResult(text, {
        origin: file.name,
      });
      renderReport();
      setStatus(elements.reportStatus,
        '旧版策略结果已迁移，来源/版本/失败分支见下方信封。', 'ok');
    } catch (err) {
      setStatus(elements.reportStatus,
        `旧结果导入失败：${err.message}`, 'error');
    } finally {
      event.target.value = '';
    }
  });

  $('btn-replay').addEventListener('click', () => {
    try {
      state.report = replayResult(state.report, { reason: 'manual-replay' });
      renderReport();
      setStatus(elements.reportStatus,
        '报告已重放，来源链与失败分支保持可追溯。', 'ok');
    } catch (err) {
      setStatus(elements.reportStatus, `重放失败：${err.message}`, 'error');
    }
  });
}

function wireExport() {
  $('btn-export-zip').addEventListener('click', async () => {
    try {
      const record = await ensurePackage();
      const delivery = deliverToBrowser(record);
      setStatus(elements.exportStatus,
        `已交付 ${delivery.packageName}，共 ${delivery.entryCount} 个条目，` +
        '清单逐项校验通过。', 'ok');
    } catch (err) {
      reportExportFailure(err);
    }
  });

  $('btn-export-dir').addEventListener('click', async () => {
    try {
      const record = await ensurePackage();
      const handle = await globalThis.showDirectoryPicker?.();
      if (!handle) {
        throw new ExportGateError(
          '目录写入不可用，请使用 ZIP 下载（安全降级）',
          'capability-degraded');
      }
      const writer = {
        writeFile: async (path, bytes) => {
          const [name, ...parents] = path.split('/').reverse();
          let directory = handle;
          for (const part of parents.reverse()) {
            directory = await directory.getDirectoryHandle(part,
              { create: true });
          }
          const fileHandle = await directory.getFileHandle(name,
            { create: true });
          const writable = await fileHandle.createWritable();
          await writable.write(bytes);
          await writable.close();
        },
        removeFile: async (path) => {
          await handle.removeEntry(path, { recursive: true });
        },
      };
      const result = await deliverToDirectory(record, writer);
      setStatus(elements.exportStatus,
        `目录写入完成并已回滚保护：${result.entryCount} 个条目。`, 'ok');
    } catch (err) {
      reportExportFailure(err);
    }
  });
}

async function ensurePackage() {
  if (!state.tree || !state.report) {
    throw new ExportGateError('请先完成策略校验', 'manifest-missing');
  }
  const record = await preparePackage(state.tree, state.report, {
    refreshManifest: false,
  });
  state.lastPackage = record;
  return record;
}

function reportExportFailure(err) {
  if (err instanceof ExportGateError) {
    setStatus(elements.exportStatus,
      `导出闸门拦截（${err.failureBranch}）：${err.message}，未生成部分包。`,
      'error');
  } else {
    setStatus(elements.exportStatus,
      `导出失败并已回滚：${err.message}`, 'error');
  }
}

function wireMockPanel() {
  $('btn-mock-run').addEventListener('click', async () => {
    const baseUrl = $('mock-base-url').value.trim();
    const key = $('mock-key').value.trim() || 'demo-resource';
    const failTimes = Number($('mock-fail-times').value);
    const status = Number($('mock-status').value);
    const sessionCount = Number($('mock-sessions').value);
    elements.mockOutput.textContent = '正在注册失败场景……';

    try {
      if (typeof fetch !== 'function') {
        throw new Error('当前运行时不支持 Fetch，Mock 集成安全降级为禁用');
      }
      await configureScenario(baseUrl, {
        key, failTimes, status, latencyMs: 0,
      });
      const downloader = createDownloader({
        baseUrl,
        maxAttempts: failTimes + 3,
        baseDelayMs: 20,
        concurrency: sessionCount,
      });
      const tasks = Array.from({ length: sessionCount }, (_, index) => ({
        key,
        session: `ui-session-${index}-${Date.now().toString(36)}`,
      }));
      const started = Date.now();
      const results = await downloader.downloadAll(tasks);
      const elapsed = Date.now() - started;
      elements.mockOutput.textContent = JSON.stringify({
        ok: true,
        scenario: { key, failTimes, status },
        concurrency: sessionCount,
        elapsedMs: elapsed,
        sessions: results.map((result) => ({
          session: result.session,
          attempts: result.attempts,
          bytes: result.bytes.length,
        })),
        isolation: '每个 session 独立计数，失败次数均等于场景配置',
      }, null, 2);
    } catch (err) {
      elements.mockOutput.textContent = JSON.stringify({
        ok: false,
        error: err.message,
        safeDegradation: '离线策略校验仍可全本地运行，不受 Mock 不可用影响',
      }, null, 2);
    }
  });
}

init();
