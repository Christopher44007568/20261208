import {
  appendHistory,
  archiveTrace,
  cloneTrace,
  describeEvent,
  eventMeta,
  makeEvent,
  makeTrace,
  sanitizeState,
  validationPayload,
} from "./model.js";
import { Recorder } from "./recorder.js";
import { Replayer } from "./replayer.js";
import { Scene } from "./scene.js";

const STORAGE_KEY = "tracebench.v2";
const scene = new Scene();
let activeTrace = null;
let history = [];
let preparedFrom = { eventIndex: 0, checkpointId: "CP-000" };
let lastNode = null;
let saveTimer = 0;

const recorder = new Recorder(scene, {
  onEvent: handleRecordedEvent,
  onRefresh: () => renderTimeline(),
  onDebug: renderRuntime,
});

const replayer = new Replayer(scene, {
  onNode: handleReplayNode,
  onBind: handleBinding,
  onBlocked: handleBlockedSubmit,
  onGuard: (message) => setNodeMessage(message),
  onState: handleReplayState,
  onStop: handleReplayStop,
  onReset: handleReplayReset,
  onDebug: renderRuntime,
});

const dom = {
  recordState: document.getElementById("record-state"),
  replayState: document.getElementById("replay-state"),
  eventList: document.getElementById("event-list"),
  checkpointList: document.getElementById("checkpoint-list"),
  historyList: document.getElementById("history-list"),
  eventCount: document.getElementById("event-count"),
  checkpointCount: document.getElementById("checkpoint-count"),
  checkpointChip: document.getElementById("checkpoint-count-chip"),
  activeTraceId: document.getElementById("active-trace-id"),
  recordVersion: document.getElementById("record-version"),
  recordingHint: document.getElementById("recording-hint"),
  recordingLamp: document.getElementById("recording-lamp"),
  surfaceState: document.getElementById("surface-state-text"),
  captureMode: document.getElementById("capture-mode"),
  replayMode: document.getElementById("replay-mode"),
  listenerCount: document.getElementById("listener-count"),
  timerCount: document.getElementById("timer-count"),
  runtimeState: document.getElementById("runtime-state"),
  startRecording: document.getElementById("start-recording"),
  stopRecording: document.getElementById("stop-recording"),
  playReplay: document.getElementById("play-replay"),
  pauseReplay: document.getElementById("pause-replay"),
  stepReplay: document.getElementById("step-replay"),
  stopReplay: document.getElementById("stop-replay"),
  replayRange: document.getElementById("replay-range"),
  replayPosition: document.getElementById("replay-position"),
  replayNode: document.getElementById("replay-node"),
  nodeType: document.getElementById("node-type"),
  nodeTime: document.getElementById("node-time"),
  nodeMessage: document.getElementById("node-message"),
  nodeProgress: document.getElementById("node-progress"),
  inspectTarget: document.getElementById("inspect-target"),
  inspectBinding: document.getElementById("inspect-binding"),
  rebindCount: document.getElementById("rebind-count"),
  blockedCount: document.getElementById("blocked-count"),
  stopCard: document.getElementById("stop-card"),
  stopNode: document.getElementById("stop-node"),
  stopReason: document.getElementById("stop-reason"),
  apiStatus: document.getElementById("api-status"),
  playbackCaption: document.getElementById("playback-caption"),
  speed: document.getElementById("replay-speed"),
  form: document.getElementById("order-form"),
  guide: document.getElementById("guide-dialog"),
};

function setRecordState(text, kind = "is-idle") {
  dom.recordState.textContent = text;
  dom.recordState.className = `record-state ${kind}`;
}

function setReplayState(text, kind = "is-idle") {
  dom.replayState.textContent = text;
  dom.replayState.className = `record-state ${kind}`;
}

function setNodeMessage(message) {
  dom.nodeMessage.textContent = message;
}

function setStopCard(kind, node, reason) {
  dom.stopCard.className = `stop-card ${kind ? `is-${kind}` : "is-idle"}`;
  dom.stopNode.textContent = node;
  dom.stopReason.textContent = reason;
}

function nodeLabel(index) {
  return index < 0 ? "NODE --" : `NODE ${String(index + 1).padStart(2, "0")}`;
}

function currentTrace() {
  return activeTrace;
}

function scheduleSave() {
  if (saveTimer) clearTimeout(saveTimer);
  saveTimer = setTimeout(() => {
    saveTimer = 0;
    persistState();
  }, 350);
}

function persistState() {
  try {
    const state = {
      activeTrace: activeTrace ? cloneTrace(activeTrace) : null,
      history: history.slice(0, 10).map((trace) => cloneTrace(trace)),
    };
    localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  } catch {
    setNodeMessage("本地存储不可用，当前轨迹仍保留在内存中。");
  }
}

function restorePersistedState() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return;
    const parsed = JSON.parse(raw);
    history = Array.isArray(parsed.history) ? parsed.history : [];
    if (parsed.activeTrace && Array.isArray(parsed.activeTrace.events)) {
      activeTrace = parsed.activeTrace;
      activeTrace.status = "stopped";
      const lastState = activeTrace.events.at(-1)?.stateAfter || activeTrace.checkpoints.at(-1)?.state;
      if (lastState) scene.restore(lastState);
    }
  } catch {
    history = [];
  }
}

function startFreshRecording() {
  if (recorder.recording) stopRecording();
  if (replayer.active) replayer.stop("开始新录制，重放已停在当前节点");
  if (activeTrace?.events?.length) {
    history = appendHistory(history, activeTrace);
  }
  activeTrace = makeTrace(scene.snapshot(), { label: "新建分支" });
  preparedFrom = { eventIndex: 0, checkpointId: "CP-000" };
  replayer.prepare(activeTrace, { startEvent: 0, baseState: activeTrace.checkpoints[0].state });
  recorder.start(activeTrace);
  setRecordState("录制中", "is-active");
  setReplayState("待命");
  dom.startRecording.disabled = true;
  dom.stopRecording.disabled = false;
  dom.recordingLamp.className = "recording-lamp is-recording";
  dom.surfaceState.textContent = "现场录制中 · 所有可观察事件写入时间线";
  dom.recordingHint.textContent = "录制中：敏感字段只记录脱敏标记，不写入按键或值。";
  dom.playbackCaption.textContent = "录制不会触发重放；停止后可安全检查节点。";
  setStopCard("", "未发生异常", "异常分支会在这里留下明确停点。");
  renderAll();
  scheduleSave();
}

function stopRecording() {
  if (!recorder.recording) return;
  recorder.stop();
  if (activeTrace) {
    activeTrace.status = "stopped";
    activeTrace.endedAt = Date.now();
    activeTrace.version = scene.version;
  }
  dom.startRecording.disabled = false;
  dom.stopRecording.disabled = true;
  dom.recordingLamp.className = "recording-lamp";
  dom.surfaceState.textContent = "现场空闲 · 轨迹已冻结";
  dom.recordingHint.textContent = `已停止：${activeTrace?.events.length || 0} 个事件保留在本地轨迹。`;
  setRecordState("已停止");
  renderAll();
  persistState();
  if (activeTrace?.events?.length) validateTraceWithStub(activeTrace);
}

function ensureCheckpoint(eventIndex, state) {
  if (!activeTrace) return null;
  let checkpoint = activeTrace.checkpoints.find((item) => item.eventIndex === eventIndex);
  if (checkpoint) {
    if (!checkpoint.state && state) checkpoint.state = sanitizeState(state);
    return checkpoint;
  }
  const event = activeTrace.events[eventIndex];
  const fallback = activeTrace.checkpoints.filter((item) => item.eventIndex <= eventIndex).at(-1);
  const nextState = state || event?.stateAfter || fallback?.state || scene.snapshot();
  checkpoint = {
    id: `CP-${String(activeTrace.checkpoints.length).padStart(3, "0")}`,
    eventIndex,
    source: "manual",
    state: sanitizeState(nextState),
    createdAt: Date.now(),
    label: event ? describeEvent(event).primary : "录制起点",
  };
  activeTrace.checkpoints.push(checkpoint);
  activeTrace.checkpoints.sort((a, b) => a.eventIndex - b.eventIndex);
  renderCheckpoints();
  renderCounts();
  setNodeMessage(`检查点 ${checkpoint.id} 已创建于 NODE ${eventIndex + 1}。`);
  scheduleSave();
  return checkpoint;
}

function branchFromCheckpoint(checkpoint) {
  if (!activeTrace || !checkpoint) return;
  if (recorder.recording) {
    recorder.stop();
    activeTrace.status = "stopped";
  }
  if (replayer.active) replayer.stop("从检查点续录，旧重放已停止");

  const oldTrace = activeTrace;
  const inheritedEvents = oldTrace.events.slice(0, checkpoint.eventIndex + 1).map((event) => ({
    ...event,
    inherited: true,
  }));
  const inheritedCheckpoints = oldTrace.checkpoints
    .filter((item) => item.eventIndex <= checkpoint.eventIndex)
    .map((item) => ({ ...item, state: sanitizeState(item.state) }));
  const selected = inheritedCheckpoints.find((item) => item.eventIndex === checkpoint.eventIndex)
    || { ...checkpoint, state: sanitizeState(checkpoint.state) };

  history = appendHistory(history, oldTrace);
  const nextTrace = makeTrace(selected.state, {
    events: inheritedEvents,
    parent: { traceId: oldTrace.id, checkpointId: checkpoint.id, eventIndex: checkpoint.eventIndex },
    label: `自 ${checkpoint.id} 分叉`,
  });
  nextTrace.checkpoints = inheritedCheckpoints.length ? inheritedCheckpoints : [selected];
  if (!nextTrace.checkpoints.some((item) => item.eventIndex === checkpoint.eventIndex)) {
    nextTrace.checkpoints.push(selected);
    nextTrace.checkpoints.sort((a, b) => a.eventIndex - b.eventIndex);
  }
  activeTrace = nextTrace;
  preparedFrom = {
    eventIndex: checkpoint.eventIndex + 1,
    checkpointId: checkpoint.id,
    baseState: selected.state,
  };

  scene.restore(selected.state);
  replayer.prepare(activeTrace, {
    startEvent: checkpoint.eventIndex + 1,
    baseState: selected.state,
  });
  recorder.start(activeTrace);
  dom.startRecording.disabled = true;
  dom.stopRecording.disabled = false;
  dom.recordingLamp.className = "recording-lamp is-recording";
  dom.surfaceState.textContent = `从 ${checkpoint.id} 继续 · 新事件接入当前分支`;
  dom.recordingHint.textContent = `旧轨迹 ${oldTrace.id} 已归档；当前分支继承 ${checkpoint.eventIndex + 1} 个节点。`;
  setRecordState("分叉录制", "is-active");
  setReplayState("待命");
  setNodeMessage(`${checkpoint.id} 已恢复现场，继续录制会写入新分支。`);
  renderAll();
  persistState();
}

function handleRecordedEvent(event) {
  if (!activeTrace) return;
  activeTrace.events.push(event);
  activeTrace.version = scene.version;
  dom.recordingHint.textContent = `已捕获 ${activeTrace.events.length} 个事件 · 敏感输入自动脱敏。`;
  renderTimeline();
  renderCounts();
  scheduleSave();
}

function renderAll() {
  renderCounts();
  renderTimeline();
  renderCheckpoints();
  renderHistory();
  renderRuntime();
  updateControls();
}

function renderCounts() {
  const events = activeTrace?.events?.length || 0;
  const checkpoints = activeTrace?.checkpoints?.length || 0;
  dom.eventCount.textContent = String(events);
  dom.checkpointCount.textContent = String(checkpoints);
  dom.checkpointChip.textContent = `${checkpoints} 个`;
  dom.activeTraceId.textContent = activeTrace?.id || "TR-待创建";
  dom.recordVersion.textContent = `v${scene.version}`;
  dom.replayPosition.textContent = `${Math.max(0, replayer.nextIndex)} / ${events}`;
  dom.replayRange.max = String(events);
  dom.replayRange.value = String(Math.min(events, Math.max(0, replayer.nextIndex)));
}

function renderTimeline() {
  dom.eventList.textContent = "";
  if (!activeTrace?.events?.length) {
    const empty = document.createElement("li");
    empty.className = "empty-state";
    empty.id = "event-empty";
    const glyph = document.createElement("span");
    glyph.className = "empty-glyph";
    glyph.setAttribute("aria-hidden", "true");
    glyph.textContent = "↳";
    const title = document.createElement("p");
    title.textContent = "还没有轨迹事件";
    const copy = document.createElement("small");
    copy.textContent = "点击“开始录制”，然后在演示页移动、输入或打开弹层。";
    empty.append(glyph, title, copy);
    dom.eventList.append(empty);
    return;
  }

  activeTrace.events.forEach((event, index) => {
    const meta = eventMeta(event.type);
    const description = describeEvent(event);
    const row = document.createElement("li");
    row.className = "event-row";
    row.dataset.index = String(index);
    row.style.setProperty("--event-color", meta.color);
    row.title = `${description.primary} / ${description.secondary}`;

    const seq = document.createElement("span");
    seq.className = "event-seq";
    seq.textContent = String(index + 1).padStart(2, "0");

    const main = document.createElement("div");
    main.className = "event-main";
    const primary = document.createElement("div");
    primary.className = "event-primary";
    const strong = document.createElement("strong");
    strong.textContent = description.primary;
    primary.append(strong);
    if (event.sensitive) {
      const lock = document.createElement("span");
      lock.className = "sensitive-lock";
      lock.textContent = "REDACTED";
      primary.append(lock);
    }
    if (event.inherited) {
      const inherited = document.createElement("span");
      inherited.className = "sensitive-lock";
      inherited.textContent = "继承";
      primary.append(inherited);
    }
    const secondary = document.createElement("div");
    secondary.className = "event-secondary";
    const time = document.createElement("span");
    time.textContent = description.secondary;
    const version = document.createElement("span");
    version.textContent = `v${event.targetVersion}`;
    secondary.append(time, version);
    main.append(primary, secondary);

    const actions = document.createElement("div");
    actions.className = "event-actions";
    const resume = document.createElement("button");
    resume.type = "button";
    resume.className = "event-action";
    resume.dataset.action = "resume";
    resume.textContent = "续录";
    resume.title = "以此事件为检查点继续录制";
    const replay = document.createElement("button");
    replay.type = "button";
    replay.className = "event-action";
    replay.dataset.action = "seek";
    replay.textContent = "回放";
    replay.title = "安全重放到此节点";
    const checkpoint = document.createElement("button");
    checkpoint.type = "button";
    checkpoint.className = "event-action";
    checkpoint.dataset.action = "checkpoint";
    checkpoint.textContent = "检查点";
    checkpoint.title = "把该事件标记为可续录检查点";
    actions.append(resume, replay, checkpoint);

    row.append(seq, main, actions);
    dom.eventList.append(row);
  });
  dom.eventList.scrollTop = dom.eventList.scrollHeight;
}

function renderCheckpoints() {
  dom.checkpointList.textContent = "";
  const checkpoints = activeTrace?.checkpoints || [];
  if (!checkpoints.length) {
    const empty = document.createElement("p");
    empty.className = "muted-line";
    empty.textContent = "录制开始后自动创建 CP-000。";
    dom.checkpointList.append(empty);
    return;
  }
  for (const checkpoint of checkpoints) {
    const item = document.createElement("div");
    item.className = "checkpoint-item";
    item.dataset.checkpointId = checkpoint.id;
    item.dataset.index = String(checkpoint.eventIndex);

    const badge = document.createElement("span");
    badge.className = "checkpoint-badge";
    badge.textContent = checkpoint.id.replace("CP-", "");

    const info = document.createElement("div");
    info.className = "checkpoint-info";
    const label = document.createElement("strong");
    label.textContent = checkpoint.eventIndex < 0
      ? `${checkpoint.id} · 录制起点`
      : `${checkpoint.id} · ${checkpoint.label}`;
    const note = document.createElement("small");
    note.textContent = checkpoint.eventIndex < 0
      ? `v${checkpoint.state?.version || 1} · 初始现场`
      : `NODE ${checkpoint.eventIndex + 1} · v${checkpoint.state?.version || 1}`;
    info.append(label, note);

    const actions = document.createElement("div");
    actions.className = "checkpoint-actions";
    const resume = document.createElement("button");
    resume.type = "button";
    resume.className = "mini-button is-primary";
    resume.dataset.action = "resume";
    resume.textContent = "从此继续";
    resume.setAttribute("aria-label", `${checkpoint.id} 从检查点继续`);
    const replay = document.createElement("button");
    replay.type = "button";
    replay.className = "mini-button";
    replay.dataset.action = "replay";
    replay.textContent = "回放到此";
    replay.setAttribute("aria-label", `${checkpoint.id} 回放到此检查点`);
    actions.append(resume, replay);

    item.append(badge, info, actions);
    dom.checkpointList.append(item);
  }
}

function renderHistory() {
  dom.historyList.textContent = "";
  if (!history.length) {
    const empty = document.createElement("p");
    empty.className = "muted-line";
    empty.textContent = "从检查点继续后，旧轨迹会归档到这里。";
    dom.historyList.append(empty);
    return;
  }
  for (const trace of history) {
    const item = document.createElement("div");
    item.className = "history-item";
    item.dataset.traceId = trace.id;
    const info = document.createElement("div");
    const id = document.createElement("strong");
    id.textContent = trace.id;
    const note = document.createElement("small");
    const branch = trace.parent ? ` · 分叉自 ${trace.parent.checkpointId}` : "";
    note.textContent = `${trace.events.length} 事件${branch} · ${trace.status === "branched" ? "已分叉" : "已归档"}`;
    info.append(id, note);
    const load = document.createElement("button");
    load.type = "button";
    load.className = "mini-button";
    load.dataset.action = "load-history";
    load.dataset.traceId = trace.id;
    load.textContent = "载入";
    item.append(info, load);
    dom.historyList.append(item);
  }
}

function renderRuntime() {
  const rec = recorder.getDebugState();
  const rep = replayer.getDebugState();
  dom.listenerCount.textContent = String(rec.listeners + rep.listeners);
  dom.timerCount.textContent = String(rec.timers + rep.timers);
  dom.captureMode.textContent = recorder.recording ? "ON" : "OFF";
  dom.replayMode.textContent = replayer.active ? (replayer.running ? "PLAY" : "PAUSE") : "OFF";
  if (replayer.running) dom.runtimeState.textContent = "重放中";
  else if (recorder.recording) dom.runtimeState.textContent = "录制中";
  else if (replayer.active) dom.runtimeState.textContent = "已暂停";
  else dom.runtimeState.textContent = "空闲";
  updateControls();
}

function updateControls() {
  const hasEvents = Boolean(activeTrace?.events?.length);
  dom.startRecording.disabled = recorder.recording || replayer.running;
  dom.stopRecording.disabled = !recorder.recording;
  dom.playReplay.disabled = !hasEvents || replayer.running;
  dom.pauseReplay.disabled = !replayer.running;
  dom.stepReplay.disabled = !hasEvents || replayer.running;
  dom.stopReplay.disabled = !replayer.active && !replayer.trace;
  dom.replayRange.max = String(activeTrace?.events?.length || 0);
  dom.replayRange.value = String(Math.min(activeTrace?.events?.length || 0, Math.max(0, replayer.nextIndex)));
}

function prepareWholeTrace() {
  const base = activeTrace?.checkpoints?.find((item) => item.eventIndex === -1) || activeTrace?.checkpoints?.[0];
  replayer.prepare(activeTrace, { startEvent: 0, baseState: base?.state || scene.snapshot() });
}

function playReplay() {
  if (!activeTrace?.events?.length) {
    setNodeMessage("没有可重放的事件。先录制一条轨迹。");
    return;
  }
  if (recorder.recording) stopRecording();
  if (!replayer.active) prepareWholeTrace();
  replayer.setSpeed(dom.speed.value);
  replayer.play();
  renderRuntime();
}

function playFromCheckpoint(checkpoint) {
  if (!activeTrace?.events?.length || !checkpoint) return;
  if (recorder.recording) stopRecording();
  if (replayer.active) replayer.stop("切换检查点重放");
  replayer.prepare(activeTrace, {
    startEvent: checkpoint.eventIndex + 1,
    baseState: checkpoint.state,
  });
  replayer.setSpeed(dom.speed.value);
  setNodeMessage(`从 ${checkpoint.id} 之后开始安全重放。`);
  if (checkpoint.eventIndex + 1 < activeTrace.events.length) replayer.play();
  else {
    setReplayState("已定位", "is-replay");
    dom.stopReplay.disabled = false;
  }
  renderRuntime();
}

function seekToNode(eventIndex) {
  if (!activeTrace?.events?.length) return;
  if (recorder.recording) stopRecording();
  if (replayer.active) replayer.stop("切换重放定位");
  const base = activeTrace.checkpoints.find((item) => item.eventIndex === -1) || activeTrace.checkpoints[0];
  replayer.prepare(activeTrace, { startEvent: 0, baseState: base?.state });
  replayer.setSpeed(dom.speed.value);
  replayer.seek(eventIndex + 1);
  renderRuntime();
}

function pauseReplay() {
  if (!replayer.running) return;
  replayer.pause();
  renderRuntime();
}

function stepReplay() {
  if (!activeTrace?.events?.length) return;
  if (recorder.recording) stopRecording();
  if (!replayer.active) prepareWholeTrace();
  replayer.setSpeed(dom.speed.value);
  replayer.step();
  renderRuntime();
}

function stopReplay() {
  if (recorder.recording) stopRecording();
  replayer.stop("用户手动停止重放");
  renderRuntime();
}

function handleReplayReset(data) {
  dom.replayRange.max = String(data.total);
  dom.replayRange.value = String(data.nextIndex);
  dom.replayPosition.textContent = `${data.nextIndex} / ${data.total}`;
  dom.replayNode.textContent = nodeLabel(data.nextIndex - 1);
  dom.nodeType.textContent = data.nextIndex > 0 ? "检查点之后待执行" : "等待首个节点";
  dom.nodeTime.textContent = "—";
  dom.nodeProgress.style.width = `${data.total ? (data.nextIndex / data.total) * 100 : 0}%`;
  dom.inspectTarget.textContent = "—";
  dom.inspectBinding.textContent = "—";
  dom.rebindCount.textContent = "0";
  dom.blockedCount.textContent = "0";
  setReplayState("已就绪", "is-replay");
  renderRuntime();
}

function handleReplayNode(data) {
  lastNode = data;
  const event = data.event;
  dom.replayNode.textContent = `NODE ${String(data.node).padStart(2, "0")}`;
  dom.nodeType.textContent = `${data.typeLabel} · ${event.targetLabel || eventMeta(event.type).label}`;
  dom.nodeTime.textContent = `T+${data.time}`;
  dom.nodeProgress.style.width = `${data.total ? ((data.index + 1) / data.total) * 100 : 0}%`;
  dom.replayPosition.textContent = `${data.index + 1} / ${data.total}`;
  dom.replayRange.value = String(data.index + 1);
  dom.rebindCount.textContent = String(data.reboundCount);
  dom.blockedCount.textContent = String(data.blockedSubmits);
  if (event.sensitive) setNodeMessage("敏感输入节点已跳过内容，仅保留脱敏标记。");
  else if (event.targetId === "submit-order") setNodeMessage("提交意图已拦截：真实提交计数保持不变。");
  else if (data.binding?.strategy === "semantic-key" || data.binding?.strategy === "target-label") {
    setNodeMessage(`目标已按 ${data.binding.strategy} 重新绑定。`);
  } else setNodeMessage(data.silent ? "已安全定位到该节点。" : "节点已安全执行。");
  updateControls();
}

function handleBinding(binding) {
  if (!binding) return;
  dom.inspectTarget.textContent = binding.target || "—";
  const labels = {
    exact: "稳定 ID · 精确绑定",
    "stable-id": "稳定 ID · 版本变化",
    "semantic-key": "语义键 · 重新绑定",
    "target-label": "可访问标签 · 回退绑定",
    surface: "工作区表面",
    waiting: "等待重放",
    "submit-guard": "提交守卫",
  };
  dom.inspectBinding.textContent = labels[binding.strategy] || binding.strategy || "—";
  dom.rebindCount.textContent = String(binding.rebound || 0);
}

function handleBlockedSubmit(count) {
  dom.blockedCount.textContent = String(count);
  setNodeMessage(`提交拦截器已工作 ${count} 次；真实提交计数 ${scene.submitted}。`);
}

function handleReplayState(status) {
  if (status === "playing" || status === "active") {
    setReplayState("播放中", "is-replay");
    dom.recordingLamp.className = "recording-lamp is-replaying";
    dom.surfaceState.textContent = "安全重放中 · 原生提交被锁定";
    dom.playbackCaption.textContent = "沙箱正在执行视觉节点；不会调用真实提交。";
  } else if (status === "paused" || status === "stepped" || status === "seeking") {
    setReplayState(status === "stepped" ? "单步" : "已暂停", "is-replay");
    dom.recordingLamp.className = "recording-lamp is-replaying";
    dom.surfaceState.textContent = "重放暂停 · 资源监听保持";
    dom.playbackCaption.textContent = "暂停仅清除计时器；停止重放会释放全部资源。";
  } else if (status === "completed") {
    setReplayState("已完成", "is-active");
  } else if (status === "stopped") {
    setReplayState("已停止");
  }
  renderRuntime();
}

function handleReplayStop(info) {
  scene.stopVisualTimers();
  dom.recordingLamp.className = "recording-lamp";
  if (info.status === "error") {
    setReplayState("异常停止", "is-error");
    setStopCard("error", `NODE ${String(info.node).padStart(2, "0")} · ${info.errorName || "分支异常"}`, info.reason);
    dom.replayNode.textContent = `NODE ${String(info.node).padStart(2, "0")}`;
    dom.surfaceState.textContent = `分支异常 · 已停在 NODE ${String(info.node).padStart(2, "0")}`;
    dom.playbackCaption.textContent = "异常分支已冻结；监听与计时器均已释放。";
    setNodeMessage(`${info.reason} · ${info.source}`);
  } else if (info.status === "complete") {
    setReplayState("已完成", "is-active");
    setStopCard("success", "完整节点 · 无异常", info.reason);
    dom.surfaceState.textContent = "重放完成 · 现场可继续编辑";
    dom.playbackCaption.textContent = "全部节点安全完成；真实提交 0 次。";
    setNodeMessage(info.reason);
  } else {
    setReplayState("已停止");
    setStopCard("", `NODE ${String(info.node).padStart(2, "0")} · 手动停止`, info.reason);
    dom.surfaceState.textContent = `重放停止 · 停在 NODE ${String(info.node).padStart(2, "0")}`;
    dom.playbackCaption.textContent = "监听器与计时器已释放，可重新操作现场。";
    setNodeMessage(`${info.reason}；资源已释放。`);
  }
  renderRuntime();
}

function interruptForManualAction(actionName) {
  if (!replayer.active) return false;
  const node = replayer.currentIndex >= 0 ? replayer.currentIndex + 1 : 0;
  replayer.stop(`用户在 NODE ${String(node).padStart(2, "0")} 手动执行：${actionName}`);
  scene.showToast(`重放已停在 NODE ${String(node).padStart(2, "0")}，再应用现场操作`);
  return true;
}

function shiftLayout() {
  interruptForManualAction("扰动布局");
  const from = scene.version;
  const result = scene.shiftLayout();
  if (recorder.recording) {
    recorder.recordCustom({
      type: "layout",
      layout: scene.layout,
      fromVersion: from,
      toVersion: result.to,
      targetKey: "scene-layout",
      targetLabel: "布局控制",
      stateAfter: scene.snapshot(),
    }, { target: { targetId: "", targetKey: "scene-layout", targetLabel: "布局控制", sensitive: false } });
  }
  dom.surfaceState.textContent = `布局已扰动 · 目标版本 v${result.to}`;
  scene.showToast(`布局错位，目标版本升至 v${result.to}`);
  renderCounts();
  renderRuntime();
}

function mutateTarget() {
  interruptForManualAction("替换目标节点");
  const from = scene.version;
  const result = scene.mutateTarget();
  if (recorder.recording) {
    recorder.recordCustom({
      type: "target",
      fromVersion: from,
      toVersion: result.to,
      targetKey: "offer-button",
      targetLabel: "优惠按钮",
      stateAfter: scene.snapshot(),
    }, { target: { targetId: "", targetKey: "offer-button", targetLabel: "优惠按钮", sensitive: false } });
  }
  dom.surfaceState.textContent = `目标节点已替换 · 目标版本 v${result.to}`;
  scene.showToast(`优惠按钮已替换并升级为 v${result.to}，重放将重新绑定`);
  renderCounts();
  renderRuntime();
}

function loadHistoryTrace(traceId) {
  const found = history.find((trace) => trace.id === traceId);
  if (!found) return;
  if (recorder.recording) stopRecording();
  if (replayer.active) replayer.stop("载入历史轨迹");
  if (activeTrace?.events?.length && activeTrace.id !== traceId) {
    history = appendHistory(history, activeTrace);
  }
  history = history.filter((trace) => trace.id !== traceId);
  activeTrace = cloneTrace(found);
  activeTrace.status = "stopped";
  const state = activeTrace.events.at(-1)?.stateAfter || activeTrace.checkpoints.at(-1)?.state;
  if (state) scene.restore(state);
  preparedFrom = { eventIndex: 0, checkpointId: activeTrace.checkpoints[0]?.id || "CP-000" };
  dom.recordingHint.textContent = `已载入 ${activeTrace.id}；可从任一检查点继续。`;
  dom.surfaceState.textContent = "历史轨迹已载入 · 只读重放就绪";
  setRecordState("已载入");
  setReplayState("待命");
  setNodeMessage("历史轨迹已载入。选择检查点继续，或直接安全重放。");
  renderAll();
  scheduleSave();
}

function resetDemo() {
  if (recorder.recording) recorder.stop();
  if (replayer.active) replayer.stop("重置演示中断重放");
  if (activeTrace?.events?.length) history = appendHistory(history, activeTrace);
  activeTrace = null;
  replayer.release({ keepNode: false });
  replayer.trace = null;
  replayer.events = [];
  replayer.nextIndex = 0;
  replayer.currentIndex = -1;
  replayer.lastStop = null;
  scene.reset();
  preparedFrom = { eventIndex: 0, checkpointId: "CP-000" };
  lastNode = null;
  dom.startRecording.disabled = false;
  dom.stopRecording.disabled = true;
  dom.recordingLamp.className = "recording-lamp";
  dom.surfaceState.textContent = "现场已重置 · 可开始新的演示";
  dom.recordingHint.textContent = "现场已归零；历史归档仍保留在左侧。";
  setRecordState("待机");
  setReplayState("待命");
  setNodeMessage("新的演示现场已就绪。");
  setStopCard("", "未发生异常", "异常分支会在这里留下明确停点。");
  dom.replayNode.textContent = "NODE --";
  dom.nodeType.textContent = "尚未载入事件";
  dom.nodeTime.textContent = "—";
  dom.nodeProgress.style.width = "0%";
  dom.inspectTarget.textContent = "—";
  dom.inspectBinding.textContent = "—";
  dom.rebindCount.textContent = "0";
  dom.blockedCount.textContent = "0";
  renderAll();
  scheduleSave();
}

function injectFailureBranch() {
  if (recorder.recording) stopRecording();
  if (replayer.active) replayer.stop("注入异常节点前停止旧重放");
  if (!activeTrace) activeTrace = makeTrace(scene.snapshot(), { label: "异常验证轨迹" });
  const version = scene.version;
  const failure = makeEvent({
    type: "overlay",
    targetId: "ghost-target",
    targetKey: "ghost-target",
    targetLabel: "漂移目标",
    targetVersion: version + 1,
    overlayVisible: true,
    stateAfter: scene.snapshot(),
  }, { seq: activeTrace.events.length + 1, version });
  activeTrace.events.push(failure);
  activeTrace.status = "stopped";
  renderAll();
  scheduleSave();
  validateTraceWithStub(activeTrace);
  setNodeMessage(`异常目标节点已插入 NODE ${String(activeTrace.events.length).padStart(2, "0")}。播放后会在该节点明确停止。`);
  scene.showToast("已注入异常分支；播放重放验证显式停点");
}

async function checkStub() {
  const dot = document.createElement("i");
  dot.className = "dot";
  try {
    const [healthResponse, targetResponse] = await Promise.all([
      fetch("/api/health", { headers: { Accept: "application/json" } }),
      fetch("/api/stub/targets", { headers: { Accept: "application/json" } }),
    ]);
    if (!healthResponse.ok || !targetResponse.ok) throw new Error("stub unavailable");
    const health = await healthResponse.json();
    const targets = await targetResponse.json();
    dot.className = "dot is-live";
    dom.apiStatus.replaceChildren(dot);
    dom.apiStatus.append(document.createTextNode(
      `Go 桩在线 · ${targets.targets?.length || 0} 目标 · 无外部资源`,
    ));
    if (health.externalResources) throw new Error("external resources reported");
  } catch {
    dot.className = "dot is-error";
    dom.apiStatus.replaceChildren(dot, document.createTextNode("接口桩离线 · 页面仍可独立录制"));
  }
}

async function validateTraceWithStub(trace) {
  try {
    const response = await fetch("/api/stub/replay", {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify(validationPayload(trace)),
    });
    const result = await response.json();
    if (result.externalResources || result.selectionChanged) {
      setNodeMessage("接口桩返回了非纯本地状态，已忽略其结果。");
      return;
    }
    const rejected = result.findings?.rejected?.length || 0;
    const dot = dom.apiStatus.querySelector(".dot") || document.createElement("i");
    dot.className = "dot is-live";
    dom.apiStatus.replaceChildren(dot);
    dom.apiStatus.append(document.createTextNode(
      `Go 桩校验 ${result.validatedEvents || 0} 节点 · ${rejected ? `${rejected} 个拒绝` : "全部可重放"} · 0 外部资源`,
    ));
    setNodeMessage(rejected
      ? `接口桩标记 ${rejected} 个异常分支；页面不会改变选择或执行外部请求。`
      : `接口桩校验通过：${trace.events.length} 节点，提交与选择均保持安全。`);
  } catch {
    setNodeMessage("接口桩暂不可用；本地安全重放不受影响。");
  }
}

function handleTimelineAction(event) {
  const button = event.target.closest("[data-action]");
  if (!button) return;
  const row = button.closest(".event-row");
  if (!row) return;
  const index = Number(row.dataset.index);
  if (button.dataset.action === "resume") {
    const checkpoint = ensureCheckpoint(index);
    branchFromCheckpoint(checkpoint);
  } else if (button.dataset.action === "seek") {
    seekToNode(index);
  } else if (button.dataset.action === "checkpoint") {
    const checkpoint = ensureCheckpoint(index);
    if (checkpoint) scene.showToast(`${checkpoint.id} 已标记为检查点，可从该事件继续`);
  }
}

function handleCheckpointAction(event) {
  const button = event.target.closest("[data-action]");
  if (!button) return;
  const item = button.closest(".checkpoint-item");
  if (!item || !activeTrace) return;
  const checkpoint = activeTrace.checkpoints.find((entry) => entry.id === item.dataset.checkpointId);
  if (!checkpoint) return;
  if (button.dataset.action === "resume") branchFromCheckpoint(checkpoint);
  if (button.dataset.action === "replay") playFromCheckpoint(checkpoint);
}

function handleHistoryAction(event) {
  const button = event.target.closest("[data-action='load-history']");
  if (!button) return;
  loadHistoryTrace(button.dataset.traceId);
}

function wireEvents() {
  dom.startRecording.addEventListener("click", startFreshRecording);
  dom.stopRecording.addEventListener("click", stopRecording);
  dom.playReplay.addEventListener("click", playReplay);
  dom.pauseReplay.addEventListener("click", pauseReplay);
  dom.stepReplay.addEventListener("click", stepReplay);
  dom.stopReplay.addEventListener("click", stopReplay);
  dom.speed.addEventListener("change", () => replayer.setSpeed(dom.speed.value));
  dom.replayRange.addEventListener("change", () => {
    if (!activeTrace?.events?.length || recorder.recording) return;
    if (replayer.active) replayer.stop("拖动进度定位重放节点");
    prepareWholeTrace();
    replayer.seek(Number(dom.replayRange.value) || 0);
    renderRuntime();
  });

  document.getElementById("shift-layout").addEventListener("click", shiftLayout);
  document.getElementById("mutate-target").addEventListener("click", mutateTarget);
  document.addEventListener("click", (event) => {
    const offerButton = event.target.closest?.("[data-target-id='offer-button']");
    if (!offerButton) return;
    interruptForManualAction("打开优惠弹层");
    scene.setOverlay(true);
  });
  document.getElementById("close-offer").addEventListener("click", () => {
    interruptForManualAction("关闭优惠弹层");
    scene.setOverlay(false, { focus: false });
    document.getElementById("offer-button")?.focus({ preventScroll: true });
  });
  document.getElementById("close-offer-backdrop").addEventListener("click", () => {
    interruptForManualAction("点击弹层遮罩");
    scene.setOverlay(false, { focus: false });
  });
  document.getElementById("accept-offer").addEventListener("click", () => {
    scene.setOverlay(false, { focus: false });
    scene.showToast("回赠已收下；关闭动作也会进入轨迹");
  });

  dom.form.addEventListener("submit", (event) => {
    event.preventDefault();
    if (replayer.active) {
      replayer.blockSubmitsForUI();
      return;
    }
    scene.recordSubmission();
    scene.showToast(`真实提交计数升至 ${scene.submitted}；安全重放不会重复提交`);
  });

  dom.eventList.addEventListener("click", handleTimelineAction);
  dom.checkpointList.addEventListener("click", handleCheckpointAction);
  dom.historyList.addEventListener("click", handleHistoryAction);
  document.getElementById("clear-history").addEventListener("click", () => {
    history = [];
    renderHistory();
    scheduleSave();
  });
  document.getElementById("reset-demo").addEventListener("click", resetDemo);
  document.getElementById("inject-failure").addEventListener("click", injectFailureBranch);
  document.getElementById("open-guide").addEventListener("click", () => dom.guide.showModal());
  document.getElementById("close-guide").addEventListener("click", () => dom.guide.close());
  document.getElementById("confirm-guide").addEventListener("click", () => dom.guide.close());

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && scene.overlay) scene.setOverlay(false, { focus: false });
  });

  window.addEventListener("beforeunload", () => {
    recorder.stop({ flush: false, silent: true });
    replayer.release();
  });
}

function debugSnapshot() {
  return {
    traceId: activeTrace?.id || null,
    status: activeTrace?.status || "idle",
    version: scene.version,
    overlay: scene.overlay,
    submitted: scene.submitted,
    eventCount: activeTrace?.events?.length || 0,
    checkpointCount: activeTrace?.checkpoints?.length || 0,
    events: (activeTrace?.events || []).map((event) => ({
      id: event.id,
      type: event.type,
      targetId: event.targetId,
      targetVersion: event.targetVersion,
      sensitive: event.sensitive,
      redacted: event.redacted,
      key: event.sensitive ? undefined : event.key,
    })),
    checkpoints: (activeTrace?.checkpoints || []).map((checkpoint) => ({
      id: checkpoint.id,
      eventIndex: checkpoint.eventIndex,
      state: sanitizeState(checkpoint.state),
    })),
    history: history.map((trace) => ({ id: trace.id, events: trace.events.length, status: trace.status })),
    recorder: recorder.getDebugState(),
    replayer: replayer.getDebugState(),
    currentIndex: replayer.currentIndex,
    nextIndex: replayer.nextIndex,
    lastStop: replayer.lastStop,
    blockedSubmits: replayer.blockedSubmits,
    rebinds: replayer.reboundCount,
  };
}

window.__traceBench = {
  getState: debugSnapshot,
  stopAll() {
    recorder.stop({ flush: false, silent: true });
    replayer.stop("调试接口停止全部重放");
    scene.stopVisualTimers();
    if (saveTimer) clearTimeout(saveTimer);
    saveTimer = 0;
    renderRuntime();
    return debugSnapshot();
  },
};

function init() {
  restorePersistedState();
  wireEvents();
  renderAll();
  checkStub();
  if (activeTrace) {
    setRecordState(activeTrace.status === "recording" ? "已恢复" : "已载入");
    setNodeMessage(`已恢复轨迹 ${activeTrace.id}，可从任一检查点继续或重放。`);
  } else {
    setRecordState("待机");
    setReplayState("待命");
  }
}

init();
