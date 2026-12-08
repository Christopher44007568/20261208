import { PluginClient } from './plugin-client.js';
import { addInboxItems, logMessage } from './plugin-workspace.js';
import { createId, escapeHtml, shortId } from './protocol.js';

const params = new URLSearchParams(window.location.search);
const zone = params.get('zone') || 'source-report';
const kind = params.get('kind') || 'source';

const ZONE_META = {
  'source-report': {
    label: '报表来源插件',
    title: '① 报表来源插件',
    targets: [
      ['system-clipboard', '系统剪贴板'],
      ['target-editor', '目标富文本编辑区'],
      ['table-zone', '表格嵌入区域'],
    ],
    draft: '<p><strong>季度报表草稿</strong></p><p>营收环比增长 <b>18.4%</b>，尚未提交到目标区域。</p>',
    payload: '季度报表：营收环比增长 18.4%。\n数据来源：报表来源插件。',
  },
  'target-editor': {
    label: '目标富文本编辑区',
    title: '② 目标富文本编辑器',
    targets: [
      ['system-clipboard', '系统剪贴板 / Go 数据源'],
      ['source-report', '报表来源插件'],
      ['table-zone', '表格嵌入区域'],
    ],
    draft: '<p>这是目标编辑器中尚未提交的草稿。</p><p>远端结果到达时，不应覆盖这里的文字和光标。</p>',
    payload: '目标编辑器待复制内容：跨区域剪贴板草稿。',
  },
  'table-zone': {
    label: '表格嵌入区域',
    title: '③ 表格插件区域',
    targets: [
      ['system-clipboard', '系统剪贴板 / Go 数据源'],
      ['target-editor', '目标富文本编辑区'],
      ['source-report', '报表来源插件'],
    ],
    draft: '<table><thead><tr><th>区域</th><th>数值</th></tr></thead><tbody><tr><td>华东</td><td>128</td></tr><tr><td>华南</td><td>96</td></tr></tbody></table>',
    payload: '区域,数值\n华东,128\n华南,96',
  },
};

const meta = ZONE_META[zone] || ZONE_META['source-report'];
document.body.dataset.zone = zone;
document.getElementById('pluginTitle').textContent = meta.title;
document.getElementById('pluginRegion').textContent = `${zone} · ${kind} · 等待宿主握手`;
document.getElementById('workspaceTitle').textContent = `${meta.label} · 本地草稿`;

const directionSelect = document.getElementById('directionSelect');
const targetSelect = document.getElementById('targetSelect');
const formatChecks = document.getElementById('formatChecks');
const payloadField = document.getElementById('payloadField');
const payloadInput = document.getElementById('payloadInput');
const sendRequestBtn = document.getElementById('sendRequestBtn');
const autoRepeatBtn = document.getElementById('autoRepeatBtn');
const cancelLastBtn = document.getElementById('cancelLastBtn');
const destroySelfBtn = document.getElementById('destroySelfBtn');
const lastRequestText = document.getElementById('lastRequestText');
const connectionBadge = document.getElementById('connectionBadge');
const messageLog = document.getElementById('messageLog');
const inbox = document.getElementById('inbox');
const draftArea = document.getElementById('draftArea');

for (const [value, label] of meta.targets) {
  const option = document.createElement('option');
  option.value = value;
  option.textContent = label;
  targetSelect.appendChild(option);
}
draftArea.innerHTML = meta.draft;
payloadInput.value = meta.payload;

const client = new PluginClient({ zone, label: meta.label, kind });
window.__clipboardPluginClient = client;
const outgoingDirections = new Map();
let lastDescriptor = null;
let savedSelectionRange = null;

function selectedFormats() {
  return [...formatChecks.querySelectorAll('input:checked')].map((input) => input.value);
}

function textToHtml(text) {
  return String(text || '').split(/\r?\n/).map((line) => `<p>${escapeHtml(line)}</p>`).join('');
}

function buildDescriptor() {
  const formats = selectedFormats();
  if (formats.length === 0) throw new Error('请至少选择一种格式');
  const targetId = targetSelect.value;
  const targetLabel = targetSelect.selectedOptions[0]?.textContent || targetId;
  const direction = directionSelect.value;
  const items = [];
  if (direction === 'copy') {
    const payload = payloadInput.value;
    for (const format of formats) {
      if (format === 'text/plain') items.push({ format, data: payload });
      else if (format === 'text/html') items.push({ format, data: textToHtml(payload) });
      else if (format === 'application/json') {
        items.push({ format, data: JSON.stringify({ zone, kind, payload, at: new Date().toISOString() }, null, 2) });
      } else {
        items.push({ format, data: JSON.stringify({ zone, kind, format, payload }) });
      }
    }
  }
  return {
    direction,
    formats,
    target: {
      id: targetId,
      label: targetLabel,
      kind: targetId === 'system-clipboard' ? 'clipboard' : 'frame',
      origin: window.location.origin,
    },
    automatic: false,
    items,
  };
}

function sendCurrent(automatic) {
  let descriptor;
  try {
    descriptor = automatic && lastDescriptor ? { ...lastDescriptor, automatic: true } : { ...buildDescriptor(), automatic };
  } catch (error) {
    logMessage(messageLog, error.message, 'bad');
    return;
  }
  lastDescriptor = descriptor;
  const requestId = createId('req');
  outgoingDirections.set(requestId, descriptor.direction);
  const sent = client.sendRequest({ ...descriptor, requestId });
  lastRequestText.textContent = `最后请求 ${shortId(requestId, 12)} · ${descriptor.direction} · ${descriptor.formats.join(',')} → ${descriptor.target.label}`;
  logMessage(
    messageLog,
    `${automatic ? '自动同类请求' : '用户发起请求'} ${shortId(requestId, 12)}：${descriptor.source?.label || meta.label} → ${descriptor.target.label} [${descriptor.formats.join(', ')}]`,
    'info',
  );
}

client.on('hello-ack', (message) => {
  connectionBadge.textContent = `已连接 · ${shortId(client.instanceId, 10)}`;
  connectionBadge.className = 'badge succeeded';
  document.getElementById('pluginRegion').textContent =
    `${zone} · 实例 ${client.instanceId.slice(0, 18)}… · 宿主会话 ${shortId(message.hostSessionId, 12)}`;
  logMessage(messageLog, `宿主握手确认，hostSession=${shortId(message.hostSessionId, 12)}`, 'ok');
});

client.on('consent', (message) => {
  logMessage(messageLog, `宿主同意事件：${message.decision}（${shortId(message.requestId, 10)}）`, 'info');
});

client.on('result', (message) => {
  const direction = outgoingDirections.get(message.requestId);
  if (message.decision === 'succeeded') {
    logMessage(messageLog, `协商成功 ${shortId(message.requestId, 10)}，回执 ${shortId(message.result?.receiptId || '', 10)}`, 'ok');
    if (direction === 'read' && message.result?.items?.length) {
      addInboxItems(inbox, message.result.items, draftArea);
      logMessage(messageLog, `读取结果 ${message.result.items.length} 项已进入暂存区，未自动写入草稿`, 'ok');
    }
    outgoingDirections.delete(message.requestId);
    return;
  }
  if (message.reason === 'same-class-rejected') {
    logMessage(messageLog, `同类请求被宿主拒绝策略抑制，未弹出确认框：${shortId(message.requestId, 10)}`, 'bad');
    return;
  }
  if (message.decision === 'denied') {
    logMessage(messageLog, `用户拒绝请求 ${shortId(message.requestId, 10)}；同类后续将被抑制`, 'bad');
  } else if (message.decision === 'canceled') {
    logMessage(messageLog, `请求已撤销 ${shortId(message.requestId, 10)}`, 'info');
  } else if (message.decision === 'failed') {
    logMessage(messageLog, `请求失败 ${shortId(message.requestId, 10)}：${message.error?.message || 'unknown'}；可在宿主台账同身份重试`, 'bad');
  }
  outgoingDirections.delete(message.requestId);
});

client.on('delivery', (message) => {
  addInboxItems(inbox, message.items || [], draftArea);
  const sourceLabel = message.sourceRegion?.label || '宿主';
  logMessage(messageLog, `收到 ${sourceLabel} 经宿主确认后投递 ${message.items?.length || 0} 项 → ${meta.label} 暂存区`, 'ok');
});

client.on('revoke', (message) => {
  logMessage(messageLog, `宿主撤销未完成请求 ${shortId(message.requestId, 10)}：${message.reason || ''}`, 'info');
});

directionSelect.addEventListener('change', () => {
  payloadField.hidden = directionSelect.value === 'read';
});
sendRequestBtn.addEventListener('click', () => sendCurrent(false));
autoRepeatBtn.addEventListener('click', () => sendCurrent(true));
cancelLastBtn.addEventListener('click', () => {
  const requestId = client.lastRequest?.requestId;
  if (!requestId) {
    logMessage(messageLog, '当前没有可撤销的最后请求', 'info');
    return;
  }
  client.cancelRequest(requestId);
  logMessage(messageLog, `已请求宿主撤销 ${shortId(requestId, 10)}`, 'info');
});
destroySelfBtn.addEventListener('click', () => {
  logMessage(messageLog, '插件请求销毁自身实例；宿主将撤销关联未完成请求并移除 iframe', 'bad');
  client.destroy();
});

document.addEventListener('selectionchange', () => {
  const selection = window.getSelection();
  if (selection.rangeCount > 0 && draftArea.contains(selection.anchorNode)) {
    savedSelectionRange = selection.getRangeAt(0).cloneRange();
  }
});
document.addEventListener('visibilitychange', () => {
  if (document.hidden) return;
  if (savedSelectionRange) {
    requestAnimationFrame(() => {
      draftArea.focus({ preventScroll: true });
      const selection = window.getSelection();
      selection.removeAllRanges();
      selection.addRange(savedSelectionRange);
    });
  }
  logMessage(messageLog, '页面重新可见：本地草稿与选择保持不变，继续同步协商状态', 'info');
});

client.start();
logMessage(messageLog, `插件实例 ${client.instanceId.slice(0, 18)}… 已加载，等待宿主应答`, 'info');
