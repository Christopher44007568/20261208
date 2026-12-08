import { ClipboardApi } from './api-client.js';
import { NegotiatorCore } from './negotiator-core.js';
import {
  HOST_SOURCE,
  MessageType,
  PROTOCOL_VERSION,
  escapeHtml,
} from './protocol.js';
import {
  renderConsentOverlay,
  renderLedger,
  renderPolicyList,
  renderPluginInstances,
  showToast,
} from './host-ui.js';
import { deliverConfirmedToTarget, writeClipboardItems } from './clipboard-broker.js';

const REGION_META = {
  'host-console': { label: '宿主演练台', kind: 'frame' },
  'source-report': { label: '报表来源插件', kind: 'frame' },
  'target-editor': { label: '目标富文本编辑区', kind: 'frame' },
  'table-zone': { label: '表格嵌入区域', kind: 'frame' },
  'system-clipboard': { label: '系统剪贴板', kind: 'clipboard' },
};

const FRAME_SOURCES = {
  'source-report': '/frames/plugin.html?zone=source-report&kind=source',
  'target-editor': '/frames/plugin.html?zone=target-editor&kind=editor',
  'table-zone': '/frames/plugin.html?zone=table-zone&kind=table',
};

const elements = {
  apiStatus: document.getElementById('apiStatus'),
  scenarioSelect: document.getElementById('scenarioSelect'),
  applyScenarioBtn: document.getElementById('applyScenarioBtn'),
  burstBtn: document.getElementById('burstBtn'),
  resetBackendBtn: document.getElementById('resetBackendBtn'),
  reloadHostBtn: document.getElementById('reloadHostBtn'),
  rebuildFramesBtn: document.getElementById('rebuildFramesBtn'),
  composerForm: document.getElementById('composerForm'),
  composerSource: document.getElementById('composerSource'),
  composerTarget: document.getElementById('composerTarget'),
  composerDirection: document.getElementById('composerDirection'),
  composerFormats: document.getElementById('composerFormats'),
  composerDraft: document.getElementById('composerDraft'),
  draftState: document.getElementById('draftState'),
  consentOverlay: document.getElementById('consentOverlay'),
  consentBody: document.getElementById('consentBody'),
  consentQueueText: document.getElementById('consentQueueText'),
  consentCount: document.getElementById('consentCount'),
  approveConsentBtn: document.getElementById('approveConsentBtn'),
  rejectConsentBtn: document.getElementById('rejectConsentBtn'),
  ledgerTabs: document.getElementById('ledgerTabs'),
  requestList: document.getElementById('requestList'),
  policyList: document.getElementById('policyList'),
  clearPolicyBtn: document.getElementById('clearPolicyBtn'),
  toastStack: document.getElementById('toastStack'),
};

const api = new ClipboardApi('');
const core = new NegotiatorCore({
  api,
  hostOrigin: window.location.origin,
  postToPlugin: (plugin, message) => {
    if (plugin.sourceWindow?.postMessage) {
      plugin.sourceWindow.postMessage(message, plugin.origin || window.location.origin);
    }
  },
});

window.__clipboardNegotiatorHost = core;
window.__clipboardApi = api;

let activeTab = 'all';

function regionValue(id) {
  const meta = REGION_META[id] || { label: id, kind: 'frame' };
  return { id, label: meta.label, kind: meta.kind, origin: window.location.origin };
}

function renderAll() {
  const requests = [...core.requests.values()];
  renderLedger(elements.requestList, requests, activeTab);
  renderPolicyList(elements.policyList, core.policy.list());
  renderPluginInstances(core.pluginList());
  const current = core.currentConsent();
  elements.consentQueueText.textContent = current
    ? `正在等待：${current.source.label} → ${current.target.label}`
    : core.queue.length > 0
      ? `队列中还有 ${core.queue.length} 个请求`
      : '没有待处理请求；插件可从嵌入区域发起协商';
  const pending = core.queue.length + (current ? 1 : 0);
  elements.consentCount.textContent = `${pending} 待处理`;
}

core.on('change', renderAll);
core.on('consent-changed', (state) => {
  renderConsentOverlay(elements.consentOverlay, elements.consentBody, state);
  if (state) {
    requestAnimationFrame(() => elements.approveConsentBtn.focus({ preventScroll: true }));
  }
});
core.on('plugin-destroyed', ({ plugin }) => {
  removeFrameElement(plugin.region.id);
  showToast(elements.toastStack, `插件 ${plugin.region.label} 已销毁，未完成请求已撤销`, 'info');
});
core.on('request-succeeded', async ({ state }) => {
  try {
    if (state.direction === 'copy' && state.target.kind === 'clipboard') {
      const items = state.result?.items || state.items || [];
      const outcomes = await writeClipboardItems(items);
      const failed = outcomes.filter((outcome) => !outcome.ok);
      if (failed.length === 0) {
        showToast(elements.toastStack, `已确认并写入系统剪贴板：${state.formats.join(', ')}`, 'ok');
      } else {
        showToast(elements.toastStack, `Go 协商已成功，但浏览器剪贴板写入有 ${failed.length} 项失败；台账保留结果与手动回退`, 'bad', 6500);
      }
    } else if (state.direction === 'copy') {
      const delivery = deliverConfirmedToTarget(core, state);
      if (delivery.delivered) {
        showToast(elements.toastStack, `已确认数据仅在授权后投递到 ${state.target.label}，目标区暂存等待插入`, 'ok');
      } else {
        showToast(elements.toastStack, `目标区域未连接，结果保留在台账：${state.target.label}`, 'bad');
      }
    } else {
      showToast(elements.toastStack, `已读取 ${state.formats.join(', ')}，结果已返回来源插件暂存区`, 'ok');
    }
  } catch (error) {
    showToast(elements.toastStack, `确认后的投递失败：${error.message}`, 'bad');
  }
});

window.addEventListener('message', (event) => {
  if (event.origin !== window.location.origin || event.source === window) return;
  core.handleMessage(event.data, event.source, event.origin);
});

function sendHelloRequest(frame) {
  frame?.contentWindow?.postMessage({
    source: HOST_SOURCE,
    protocol: PROTOCOL_VERSION,
    type: MessageType.HOST_HELLO_REQUEST,
  }, window.location.origin);
}

function handshakeAllFrames() {
  document.querySelectorAll('iframe.plugin-frame').forEach(sendHelloRequest);
}

document.querySelectorAll('iframe.plugin-frame').forEach((frame) => {
  frame.addEventListener('load', () => sendHelloRequest(frame));
});
window.addEventListener('load', handshakeAllFrames);
handshakeAllFrames();

function removeFrameElement(regionId) {
  const frame = document.querySelector(`iframe.plugin-frame[data-region="${CSS.escape(regionId)}"]`);
  frame?.remove();
}

function rebuildRegionFrame(regionId) {
  const card = document.querySelector(`[data-region-card="${CSS.escape(regionId)}"]`);
  if (!card || !FRAME_SOURCES[regionId]) return;
  let frame = card.querySelector('iframe.plugin-frame');
  if (frame) {
    frame.src = FRAME_SOURCES[regionId];
  } else {
    frame = document.createElement('iframe');
    frame.className = 'plugin-frame';
    frame.dataset.region = regionId;
    frame.title = `${REGION_META[regionId].label}嵌入区域`;
    frame.src = FRAME_SOURCES[regionId];
    frame.addEventListener('load', () => sendHelloRequest(frame));
    card.appendChild(frame);
  }
  sendHelloRequest(frame);
  showToast(elements.toastStack, `${REGION_META[regionId].label} 正在以新插件实例重建`, 'info');
}

const frameMutationObserver = new MutationObserver((mutations) => {
  for (const mutation of mutations) {
    for (const node of mutation.removedNodes) {
      if (!(node instanceof Element)) continue;
      const frames = node.matches?.('iframe.plugin-frame')
        ? [node]
        : [...node.querySelectorAll?.('iframe.plugin-frame') || []];
      for (const frame of frames) {
        core.destroyPlugin({ regionId: frame.dataset.region, reason: 'iframe element removed from host DOM' });
      }
    }
  }
});
frameMutationObserver.observe(document.body, { childList: true, subtree: true });

function selectedFormats() {
  return [...elements.composerFormats.querySelectorAll('input[type="checkbox"]:checked')]
    .map((input) => input.value);
}

function buildComposerItems(direction, formats, draft) {
  if (direction !== 'copy') return [];
  const items = [];
  for (const format of formats) {
    if (format === 'text/plain') {
      items.push({ format, data: draft });
    } else if (format === 'text/html') {
      const html = draft.split(/\r?\n/).map((line) => `<p>${escapeHtml(line)}</p>`).join('');
      items.push({ format, data: html });
    } else if (format === 'application/json') {
      items.push({ format, data: JSON.stringify({ source: 'host-composer', draft, at: new Date().toISOString() }, null, 2) });
    } else {
      items.push({ format, data: JSON.stringify({ format, draft, notice: 'host composer negotiated payload' }) });
    }
  }
  return items;
}

elements.composerForm.addEventListener('submit', (event) => {
  event.preventDefault();
  const formats = selectedFormats();
  if (formats.length === 0) {
    showToast(elements.toastStack, '请至少选择一种目标格式', 'bad');
    return;
  }
  const sourceId = elements.composerSource.value;
  const targetId = elements.composerTarget.value;
  const direction = elements.composerDirection.value;
  const draft = elements.composerDraft.value;
  const state = core.submitLocalRequest({
    source: regionValue(sourceId),
    target: regionValue(targetId),
    direction,
    formats,
    automatic: false,
    items: buildComposerItems(direction, formats, draft),
  });
  showToast(elements.toastStack, `已创建请求 ${state.id}，请在确认弹窗核对来源与目标`, 'info');
});

const draftElement = elements.composerDraft;
let draftSelectionSnapshot = {
  value: draftElement.value,
  start: draftElement.selectionStart,
  end: draftElement.selectionEnd,
  focused: false,
};

function saveDraftSelection() {
  draftSelectionSnapshot = {
    value: draftElement.value,
    start: draftElement.selectionStart ?? 0,
    end: draftElement.selectionEnd ?? draftElement.value.length,
    focused: document.activeElement === draftElement,
  };
}

for (const type of ['input', 'change', 'keyup', 'click', 'focus', 'select']) {
  draftElement.addEventListener(type, () => {
    saveDraftSelection();
    elements.draftState.textContent = `草稿已本地保留 ${draftElement.value.length} 字 · ${new Date().toLocaleTimeString('zh-CN', { hour12: false })}`;
  });
}

document.addEventListener('visibilitychange', () => {
  if (document.hidden) {
    saveDraftSelection();
    return;
  }
  void core.refresh();
  void checkHealth();
  if (draftSelectionSnapshot.focused) {
    requestAnimationFrame(() => {
      draftElement.focus({ preventScroll: true });
      try {
        draftElement.setSelectionRange(draftSelectionSnapshot.start, draftSelectionSnapshot.end);
      } catch {
        // Some input types do not support selection ranges; the value remains intact.
      }
    });
  }
});
window.addEventListener('pageshow', () => void core.refresh());

elements.approveConsentBtn.addEventListener('click', () => {
  const state = core.currentConsent();
  if (state) core.approve(state.id);
});
elements.rejectConsentBtn.addEventListener('click', () => {
  const state = core.currentConsent();
  if (state) core.reject(state.id);
});
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape' && core.currentConsent()) {
    core.reject(core.currentId, '用户按 Escape 拒绝');
  }
});

elements.ledgerTabs.addEventListener('click', (event) => {
  const button = event.target.closest('.tab');
  if (!button) return;
  activeTab = button.dataset.tab || 'all';
  for (const tab of elements.ledgerTabs.querySelectorAll('.tab')) {
    tab.classList.toggle('active', tab === button);
  }
  renderAll();
});

document.addEventListener('click', async (event) => {
  const regionButton = event.target.closest('button[data-region-action]');
  if (regionButton) {
    const regionId = regionButton.dataset.region;
    if (regionButton.dataset.regionAction === 'destroy') {
      core.destroyPlugin({ regionId, reason: '宿主区域管理按钮销毁插件' });
      removeFrameElement(regionId);
      showToast(elements.toastStack, `已销毁 ${REGION_META[regionId]?.label || regionId}`, 'info');
    } else {
      rebuildRegionFrame(regionId);
    }
    return;
  }

  const actionButton = event.target.closest('button[data-action]');
  if (!actionButton || !elements.requestList.contains(actionButton)) return;
  const { action, id, key } = actionButton.dataset;
  if (action === 'cancel') {
    core.cancel(id, '用户从台账撤销未完成请求');
  } else if (action === 'retry') {
    actionButton.disabled = true;
    const result = await core.retry(id);
    if (!result.ok) {
      showToast(elements.toastStack, `重试未启动：${result.error?.message || result.reason}`, 'bad');
      actionButton.disabled = false;
    }
  } else if (action === 'clear-class') {
    core.clearRejectionPolicy(key);
    showToast(elements.toastStack, '已清除该同类拒绝记忆；下次同类请求会重新询问', 'info');
  }
});

elements.clearPolicyBtn.addEventListener('click', () => {
  const count = core.clearRejectionPolicy();
  showToast(elements.toastStack, count ? `已清除 ${count} 条拒绝记忆` : '当前没有拒绝记忆', 'info');
});

elements.applyScenarioBtn.addEventListener('click', async () => {
  const mode = elements.scenarioSelect.value;
  const config = {
    mode,
    failTimes: 2,
    delayMs: mode === 'timeout' ? 300 : mode === 'concurrency' ? 25 : 0,
  };
  try {
    await api.setScenario(config);
    showToast(elements.toastStack, `Go 故障场景已切换：${mode}`, 'ok');
  } catch (error) {
    showToast(elements.toastStack, `场景切换失败：${error.message}`, 'bad');
  }
});

elements.burstBtn.addEventListener('click', () => {
  for (let index = 0; index < 8; index += 1) {
    core.submitLocalRequest({
      source: {
        id: 'burst-console',
        label: `并发演练入口 ${index + 1}`,
        kind: 'frame',
        origin: window.location.origin,
      },
      target: regionValue('system-clipboard'),
      direction: 'read',
      formats: ['application/json'],
      automatic: false,
      items: [],
    });
  }
  showToast(elements.toastStack, '8 个并发隔离请求已进入确认队列；逐个允许后由 Go 按身份独立重试', 'info', 6000);
});

elements.resetBackendBtn.addEventListener('click', async () => {
  try {
    await api.reset();
    core.resetSession();
    handshakeAllFrames();
    showToast(elements.toastStack, 'Go 后端记录、故障计数和宿主会话状态已重置', 'ok');
  } catch (error) {
    showToast(elements.toastStack, `重置失败：${error.message}`, 'bad');
  }
});

elements.reloadHostBtn.addEventListener('click', () => window.location.reload());
elements.rebuildFramesBtn.addEventListener('click', () => {
  for (const regionId of Object.keys(FRAME_SOURCES)) rebuildRegionFrame(regionId);
});

renderAll();
setInterval(() => core.refresh(), 250);
checkHealth();
setInterval(checkHealth, 5000);

async function checkHealth() {
  try {
    const health = await api.health();
    elements.apiStatus.textContent = `Go ${health.version} · ${health.status}`;
    elements.apiStatus.className = 'status-dot ok';
  } catch {
    elements.apiStatus.textContent = 'Go 服务不可用';
    elements.apiStatus.className = 'status-dot bad';
  }
}

api.getScenario().then((data) => {
  if (data?.scenario?.mode) elements.scenarioSelect.value = data.scenario.mode;
}).catch(() => {});
