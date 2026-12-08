import { ShiftAttributor } from './dom.js';
import { SOURCE_LABELS, SOURCES } from './core.js';

const SESSION_ID = `demo-${Math.random().toString(36).slice(2, 8)}`;

const tool = new ShiftAttributor({ sources: ['all'] });
tool.start();

const els = {
  badge: document.getElementById('session-badge'),
  checkboxes: document.querySelectorAll('.controls input[type="checkbox"]'),
  target: document.getElementById('target-select'),
  rerun: document.getElementById('btn-rerun'),
  clear: document.getElementById('btn-clear'),
  summary: document.getElementById('summary'),
  recordList: document.getElementById('record-list'),
  callLog: document.getElementById('call-log'),
  refreshLogs: document.getElementById('btn-refresh-logs'),
  resetServer: document.getElementById('btn-reset-server'),
};

function updateBadge() {
  const session = tool.getSession();
  els.badge.textContent = session ? `${session.taskId} · 指纹 ${session.fingerprint.slice(0, 24)}…` : '未启动';
}

function renderRecords() {
  const records = tool.getRecords();
  const summary = tool.summary();
  els.summary.textContent =
    records.length === 0
      ? '暂无记录'
      : `任务 ${summary.taskId} · 共 ${summary.total} 条 · 累计 CLS ${summary.cls.toFixed(4)} · ` +
        Object.entries(summary.bySource).map(([key, count]) => `${SOURCE_LABELS[key]} ${count}`).join(' / ');

  els.recordList.textContent = '';
  for (const record of records) {
    const li = document.createElement('li');
    const head = document.createElement('div');
    head.className = 'record-head';
    const tag = document.createElement('span');
    tag.className = `tag tag-${record.source}`;
    tag.textContent = SOURCE_LABELS[record.source] || record.source;
    const id = document.createElement('span');
    id.textContent = record.id;
    head.append(tag, id);

    const meta = document.createElement('div');
    meta.className = 'meta';
    const container = record.container
      ? `${record.container.tag}${record.container.className ? '.' + record.container.className.split(' ')[0] : ''}`
      : '无容器';
    meta.textContent = `容器: ${container} · 分值: ${record.score.toFixed(4)} · 时刻: ${Math.round(record.startTime)}ms`;
    li.append(head, meta);
    els.recordList.appendChild(li);
  }
  updateBadge();
}

tool.on('record', renderRecords);
tool.on('records', renderRecords);
tool.on('session', updateBadge);

els.checkboxes.forEach((box) => {
  box.addEventListener('change', () => {
    if (box.value === 'all' && box.checked) {
      els.checkboxes.forEach((other) => { if (other !== box) other.checked = false; });
    } else if (box.checked) {
      els.checkboxes[0].checked = false;
    }
    const selected = [...els.checkboxes].filter((item) => item.checked).map((item) => item.value);
    tool.setSources(selected.length === 0 ? ['all'] : selected);
    renderRecords();
  });
});

els.target.addEventListener('change', () => {
  const node = document.getElementById(els.target.value) || document.body;
  tool.setTarget(node);
  renderRecords();
});

els.rerun.addEventListener('click', async () => {
  tool.rerun();
  resetStageDom();
  await fetch(`/api/replay?session=${SESSION_ID}`, { method: 'POST' });
  await loadCallLogs();
  renderRecords();
});

els.clear.addEventListener('click', () => {
  tool.rerun();
  resetStageDom();
  renderRecords();
});

function resetStageDom() {
  document.getElementById('image-slot').textContent = '';
  document.getElementById('async-slot').textContent = '';
  const detail = document.getElementById('interaction-detail');
  detail.hidden = true;
  document.getElementById('interaction-btn').textContent = '展开详情';
  document.getElementById('font-sample').classList.remove('loaded');
}

async function loadImageScenario() {
  const slot = document.getElementById('image-slot');
  slot.textContent = '';
  const img = document.createElement('img');
  img.alt = '延迟加载的示例图片';
  img.addEventListener('load', () => renderRecords(), { once: true });
  img.src = `/api/image?session=${SESSION_ID}&w=320&h=180&label=${encodeURIComponent('延迟图片')}`;
  slot.appendChild(img);
  await loadCallLogs();
}

async function loadFontScenario() {
  const sample = document.getElementById('font-sample');
  try {
    const response = await fetch(`/api/font?session=${SESSION_ID}`);
    const buffer = await response.arrayBuffer();
    const face = new FontFace('ShiftDemoFont', buffer);
    await face.load();
    document.fonts.add(face);
    sample.classList.add('loaded');
  } catch (error) {
    console.warn('font load failed', error);
  }
  await loadCallLogs();
}

async function loadAsyncScenario() {
  const slot = document.getElementById('async-slot');
  try {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 800);
    const response = await fetch(`/api/async?session=${SESSION_ID}`, { signal: controller.signal });
    clearTimeout(timer);
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const payload = await response.json();
    slot.textContent = '';
    for (const item of payload.items) {
      const card = document.createElement('div');
      card.className = 'async-card';
      card.setAttribute('data-async-block', '');
      const title = document.createElement('strong');
      title.textContent = item.title;
      const body = document.createElement('p');
      body.textContent = item.body;
      card.append(title, body);
      slot.appendChild(card);
    }
  } catch (error) {
    slot.textContent = '';
    const notice = document.createElement('div');
    notice.className = 'async-card';
    notice.setAttribute('data-async-block', '');
    notice.textContent = `请求超时（${error.message}），请再次点击触发成功请求。`;
    slot.appendChild(notice);
  }
  await loadCallLogs();
  renderRecords();
}

function toggleInteractionScenario() {
  const detail = document.getElementById('interaction-detail');
  const button = document.getElementById('interaction-btn');
  detail.hidden = !detail.hidden;
  button.textContent = detail.hidden ? '展开详情' : '收起详情';
}

document.querySelectorAll('[data-scenario]').forEach((button) => {
  button.addEventListener('click', async () => {
    const scenario = button.dataset.scenario;
    if (scenario === 'image') await loadImageScenario();
    if (scenario === 'font') await loadFontScenario();
    if (scenario === 'async') await loadAsyncScenario();
    if (scenario === 'replay') {
      await fetch(`/api/replay?session=${SESSION_ID}`, { method: 'POST' });
      await loadCallLogs();
    }
    if (scenario === 'interaction') toggleInteractionScenario();
  });
});

async function loadCallLogs() {
  const response = await fetch(`/api/logs?session=${SESSION_ID}`);
  const payload = await response.json();
  els.callLog.textContent = '';
  for (const log of payload.logs || []) {
    const li = document.createElement('li');
    li.className = log.timedOut ? 'timeout' : 'ok';
    li.textContent =
      `#${log.id} 第 ${log.attempt} 次 · ${log.endpoint} · ` +
      `${log.timedOut ? '超时 504' : '成功 200'} · 延迟 ${log.delayMs}ms · ` +
      new Date(log.at).toLocaleTimeString();
    els.callLog.appendChild(li);
  }
}

els.refreshLogs.addEventListener('click', loadCallLogs);
els.resetServer.addEventListener('click', async () => {
  await fetch('/api/reset', { method: 'POST' });
  await loadCallLogs();
});

renderRecords();
loadCallLogs();
