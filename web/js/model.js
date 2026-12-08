export const EVENT_META = {
  pointerdown: { label: "指针按下", color: "#90cbb5", glyph: "P↓" },
  pointerup: { label: "指针抬起", color: "#90cbb5", glyph: "P↑" },
  pointermove: { label: "指针移动", color: "#90cbb5", glyph: "P·" },
  click: { label: "点击", color: "#90cbb5", glyph: "P←" },
  keyboard: { label: "键盘输入", color: "#cced67", glyph: "K" },
  scroll: { label: "滚动", color: "#f2bd55", glyph: "S" },
  overlay: { label: "弹层变化", color: "#e95f3c", glyph: "O" },
  layout: { label: "布局变化", color: "#cba6ff", glyph: "L" },
  target: { label: "目标变化", color: "#cba6ff", glyph: "T" },
  system: { label: "系统事件", color: "#8b938a", glyph: "•" },
};

const MAX_EVENTS = 600;
const MAX_HISTORY = 10;
const SECRET_KEYS = /(password|secret|token|card|cvv|value|text|key)/i;

export function makeID(prefix = "ID") {
  const stamp = Date.now().toString(36).toUpperCase();
  const random = Math.random().toString(36).slice(2, 6).toUpperCase();
  return `${prefix}-${stamp}${random}`;
}

export function clock(ms = 0) {
  const safe = Math.max(0, Number(ms) || 0);
  const minutes = Math.floor(safe / 60000);
  const seconds = Math.floor((safe % 60000) / 1000);
  const millis = Math.floor(safe % 1000);
  return `${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}.${String(millis).padStart(3, "0")}`;
}

export function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value));
}

export function eventMeta(type) {
  return EVENT_META[type] || EVENT_META.system;
}

export function isSensitive(value) {
  return Boolean(value && value.sensitive);
}

export function sanitizeState(state) {
  if (!state || typeof state !== "object") return null;
  const inputs = {};
  const source = state.inputs && typeof state.inputs === "object" ? state.inputs : {};
  for (const [key, value] of Object.entries(source)) {
    if (SECRET_KEYS.test(key)) continue;
    if (typeof value === "string" && value.length > 400) {
      inputs[key] = value.slice(0, 400);
    } else if (typeof value === "string" || typeof value === "boolean") {
      inputs[key] = value;
    }
  }
  return {
    version: Math.max(1, Number(state.version) || 1),
    layout: state.layout === "shifted" ? "shifted" : "standard",
    overlay: Boolean(state.overlay),
    scrollTop: Math.max(0, Number(state.scrollTop) || 0),
    scrollLeft: Math.max(0, Number(state.scrollLeft) || 0),
    inputs,
  };
}

export function makeEvent(raw, context) {
  const safe = raw && typeof raw === "object" ? raw : {};
  const sensitive = Boolean(safe.sensitive);
  const event = {
    id: safe.id || makeID("EVT"),
    seq: Number(context.seq) || 1,
    type: EVENT_META[safe.type] ? safe.type : "system",
    ts: Math.max(0, Number(safe.ts) || 0),
    targetId: safe.targetId || "",
    targetKey: safe.targetKey || "",
    targetLabel: safe.targetLabel || "",
    targetVersion: Math.max(1, Number(safe.targetVersion) || Number(context.version) || 1),
    sensitive,
    redacted: sensitive || Boolean(safe.redacted),
    x: Number(safe.x) || 0,
    y: Number(safe.y) || 0,
    scrollTop: Math.max(0, Number(safe.scrollTop) || 0),
    scrollLeft: Math.max(0, Number(safe.scrollLeft) || 0),
    overlayVisible: Boolean(safe.overlayVisible),
    layout: safe.layout === "shifted" ? "shifted" : "standard",
    fromVersion: Number(safe.fromVersion) || 0,
    toVersion: Number(safe.toVersion) || 0,
    direction: safe.direction || "",
    stateAfter: sanitizeState(safe.stateAfter),
    inherited: Boolean(safe.inherited),
  };
  if (!sensitive && safe.type === "keyboard") {
    event.key = typeof safe.key === "string" ? safe.key.slice(0, 8) : "";
    event.code = typeof safe.code === "string" ? safe.code.slice(0, 24) : "";
  }
  return event;
}

export function describeEvent(event) {
  if (!event) {
    return { primary: "尚未载入事件", secondary: "—" };
  }
  if (event.type === "keyboard" && event.sensitive) {
    return { primary: "敏感输入内容已排除", secondary: `${event.targetLabel || "敏感字段"} · REDACTED` };
  }
  if (event.type === "keyboard") {
    const key = event.key === " " ? "Space" : event.key || "key";
    return { primary: `键入 ${key}`, secondary: `${event.targetLabel || "未知目标"} · ${event.code || "keyboard"}` };
  }
  if (event.type === "scroll") {
    return { primary: `滚动至 ${Math.round(event.scrollTop)} px`, secondary: "工作区 scrollTop" };
  }
  if (event.type === "overlay") {
    return {
      primary: event.overlayVisible ? "打开优惠弹层" : "关闭优惠弹层",
      secondary: `弹层可见性 ${event.overlayVisible ? "ON" : "OFF"}`,
    };
  }
  if (event.type === "layout") {
    return {
      primary: `布局切换至 ${event.layout === "shifted" ? "错位版" : "标准版"}`,
      secondary: `目标版本 v${event.fromVersion} → v${event.toVersion}`,
    };
  }
  if (event.type === "target") {
    return {
      primary: "替换目标节点",
      secondary: `目标版本 v${event.fromVersion} → v${event.toVersion}`,
    };
  }
  const meta = eventMeta(event.type);
  return {
    primary: `${meta.label} · ${event.targetLabel || "画布空白"}`,
    secondary: event.targetId ? `${event.targetId} · v${event.targetVersion}` : `x ${Math.round(event.x)}, y ${Math.round(event.y)}`,
  };
}

export function createCheckpoint(trace, eventIndex, state, source = "manual") {
  const number = trace.checkpoints.length;
  const event = eventIndex >= 0 ? trace.events[eventIndex] : null;
  return {
    id: `CP-${String(number).padStart(3, "0")}`,
    eventIndex,
    source,
    state: sanitizeState(state),
    createdAt: Date.now(),
    label: event ? describeEvent(event).primary : "录制起点",
  };
}

export function checkpointAt(trace, eventIndex) {
  return trace?.checkpoints?.find((checkpoint) => checkpoint.eventIndex === eventIndex) || null;
}

export function addCheckpoint(trace, eventIndex, state, source = "manual") {
  const existing = checkpointAt(trace, eventIndex);
  if (existing) {
    if (!existing.state) existing.state = sanitizeState(state);
    return existing;
  }
  const checkpoint = createCheckpoint(trace, eventIndex, state, source);
  trace.checkpoints.push(checkpoint);
  trace.checkpoints.sort((a, b) => a.eventIndex - b.eventIndex);
  return checkpoint;
}

export function makeTrace(sceneState, options = {}) {
  const trace = {
    id: options.id || makeID("TR"),
    createdAt: Date.now(),
    endedAt: 0,
    status: "recording",
    version: Number(sceneState?.version) || 1,
    events: options.events || [],
    checkpoints: [],
    parent: options.parent || null,
    label: options.label || "当前分支",
  };
  trace.checkpoints.push(createCheckpoint(trace, -1, sceneState, "start"));
  return trace;
}

export function cloneTrace(trace) {
  return {
    ...trace,
    events: trace.events.map((event) => ({ ...event, stateAfter: sanitizeState(event.stateAfter) })),
    checkpoints: trace.checkpoints.map((checkpoint) => ({
      ...checkpoint,
      state: sanitizeState(checkpoint.state),
    })),
    parent: trace.parent ? { ...trace.parent } : null,
  };
}

export function archiveTrace(trace, reason = "archived") {
  const archived = cloneTrace(trace);
  archived.status = reason;
  archived.endedAt = Date.now();
  return archived;
}

export function appendHistory(history, trace) {
  const next = [archiveTrace(trace, "archived"), ...history];
  const seen = new Set();
  return next.filter((item) => {
    if (seen.has(item.id)) return false;
    seen.add(item.id);
    return true;
  }).slice(0, MAX_HISTORY);
}

export function trimEvents(events) {
  return events.slice(-MAX_EVENTS);
}

export function validationPayload(trace) {
  return {
    traceId: trace.id,
    events: trace.events.map((event) => ({
      id: event.id,
      type: event.type,
      targetId: event.targetId,
      targetVersion: event.targetVersion,
      sensitive: event.sensitive,
    })),
    checkpoints: trace.checkpoints.map((checkpoint) => ({ id: checkpoint.id, eventIndex: checkpoint.eventIndex })),
  };
}

export function findCheckpointNearest(trace, eventIndex) {
  let found = trace.checkpoints[0] || null;
  for (const checkpoint of trace.checkpoints) {
    if (checkpoint.eventIndex <= eventIndex) found = checkpoint;
  }
  return found;
}
