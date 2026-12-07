import { ApiClient } from './api-client.js';
import { AudioEngine } from './audio-engine.js';
import { TransitionOrchestrator } from './orchestrator.js';

const $ = (id) => document.getElementById(id);
const api = new ApiClient();
const engine = new AudioEngine();

const state = {
  config: null,
  sources: [],
  activeSourceId: null,
  connected: false,
};

const orchestrator = new TransitionOrchestrator(engine, {
  coalesceWindowMs: 40,
  onStagedChange: renderStaging,
});

function log(message, level = '') {
  const item = document.createElement('li');
  item.className = level;
  item.textContent = `${new Date().toLocaleTimeString()}  ${message}`;
  $('event-log').prepend(item);
}

function setModeBadge() {
  const badge = $('mode-badge');
  badge.textContent = engine.mode === 'bypass'
    ? `保守旁路 · ${engine.failureReason}`
    : engine.mode === 'full' ? '完整处理模式' : '未初始化';
  badge.className = `mode-badge ${engine.mode}`;
}

async function connect() {
  const version = $('version-select').value;
  const scenario = $('scenario-select').value;
  try {
    const [config, sourcesPayload, moduleInfo] = await Promise.all([
      api.fetchTransitions(version),
      api.fetchSources(),
      api.fetchProcessingModule(scenario),
    ]);

    state.config = config;
    state.sources = sourcesPayload.sources;
    $('config-hint').className = 'hint';
    $('config-hint').textContent =
      `已加载版本 ${config.version} 的过渡数据；合并策略 ${config.coalesce.strategy}，` +
      `暂存条目属主隔离 = ${config.staging.ownerScoped}`;

    await engine.ensureContext();
    await engine.loadBuffers(state.sources);
    engine.setRamps(Object.fromEntries(
      Object.entries(config.params).map(([name, spec]) => [name, spec.rampMs]),
    ));
    await engine.configureProcessing(moduleInfo);

    state.connected = true;
    $('play-btn').disabled = false;
    $('pause-btn').disabled = false;
    $('resume-btn').disabled = false;
    setModeBadge();
    renderSources();
    renderSliders();
    log(`链路构建完成（版本 ${config.version}，模式 ${engine.mode}）`, 'ok');
    if (engine.mode === 'bypass') log(engine.failureReason, 'warn');
  } catch (error) {
    $('config-hint').className = 'hint error';
    $('config-hint').textContent = `服务返回错误：${error.message}`;
    log(error.message, 'error');
  }
}

function renderSources() {
  const row = $('source-row');
  row.innerHTML = '';
  for (const source of state.sources) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'source-btn';
    button.textContent = source.label;
    button.addEventListener('click', () => switchSource(source.id));
    row.appendChild(button);
  }
}

function renderSliders() {
  const container = $('param-sliders');
  container.innerHTML = '';
  for (const [name, spec] of Object.entries(state.config.params)) {
    const row = document.createElement('div');
    row.className = 'slider-row';
    row.innerHTML = `
      <label>${parameterLabel(name)}</label>
      <input type="range" min="${spec.min}" max="${spec.max}" step="${spec.step}"
        value="${spec.default}" data-param="${name}" />
      <span class="value" id="value-${name}">${spec.default}</span>`;
    container.appendChild(row);

    const input = row.querySelector('input');
    input.addEventListener('input', () => {
      const value = Number(input.value);
      $('value-' + name).textContent = value;
      // Drag events are coalesced by the orchestrator's flush window.
      orchestrator.request(name, value, state.activeSourceId);
    });
  }
}

function parameterLabel(name) {
  return { gain: '增益', pan: '声像', lowpass: '低通频率' }[name] ?? name;
}

async function play() {
  if (!state.activeSourceId) {
    log('请先选择一个音源', 'warn');
    return;
  }
  await engine.play(state.activeSourceId);
  orchestrator.setOwner(state.activeSourceId);
  log(`开始播放 ${state.activeSourceId}`);
}

async function switchSource(sourceId) {
  if (!state.connected) return;
  const defaults = state.config.params;
  await orchestrator.switchOwner(sourceId, defaults);
  state.activeSourceId = sourceId;
  document.querySelectorAll('.source-btn').forEach((button, index) => {
    button.classList.toggle('active', state.sources[index].id === sourceId);
  });
  $('source-hint').textContent =
    `当前音源：${sourceId}；上一路自动化已取消，参数已重置为新音源默认值。`;
  renderSliders();
  log(`切换音源到 ${sourceId}，旧参数自动化已隔离`, 'ok');
}

function renderStaging(entries) {
  const body = $('staging-body');
  body.innerHTML = '';
  if (entries.length === 0) {
    body.innerHTML = '<tr class="empty"><td colspan="5">暂存区为空</td></tr>';
    return;
  }
  for (const entry of entries) {
    const row = document.createElement('tr');
    row.innerHTML = `
      <td>${parameterLabel(entry.parameter)}</td>
      <td>${entry.value}</td>
      <td>${entry.owner ?? '未绑定'}</td>
      <td>${entry.epoch}</td>
      <td>${entry.paused ? '已暂停' : '待收敛'}</td>`;
    body.appendChild(row);
  }
}

$('connect-btn').addEventListener('click', connect);
$('play-btn').addEventListener('click', play);
$('pause-btn').addEventListener('click', () => {
  orchestrator.pause();
  log('已暂停，自动化停止；恢复时从当前参数继续', 'warn');
});
$('resume-btn').addEventListener('click', async () => {
  await orchestrator.resume();
  log('已恢复播放，参数从当前值重新锚定', 'ok');
});

log('页面就绪，选择请求版本后点击“连接并构建链路”。');
