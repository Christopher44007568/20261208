"use strict";

const state = {
  graph: null,
  variables: {},
  session: null,
  trace: null,
  breakpoints: {},
  lastRequestId: null,
  taskAlive: false,
};

const $ = (id) => document.getElementById(id);

async function api(path, body) {
  const headers = {
    "Content-Type": "application/json",
    "X-Request-ID": state.clientRequestId || "",
  };
  const res = await fetch(path, {
    method: "POST",
    headers,
    body: JSON.stringify(body || {}),
  });
  const env = await res.json();
  state.lastRequestId = env.requestId;
  renderRequestId();
  if (!env.ok) {
    const err = new Error(env.error ? env.error.message : "请求失败");
    err.code = env.error ? env.error.code : "UNKNOWN";
    err.status = res.status;
    throw err;
  }
  return env.data;
}

async function apiGet(path) {
  const res = await fetch(path, {
    headers: { "X-Request-ID": state.clientRequestId || "" },
  });
  const env = await res.json();
  state.lastRequestId = env.requestId;
  renderRequestId();
  if (!env.ok) {
    throw new Error(env.error ? env.error.message : "请求失败");
  }
  return env.data;
}

function renderRequestId() {
  $("requestIdBadge").textContent = "requestId: " + (state.lastRequestId || "-");
}

function showToast(message, kind) {
  const toast = $("toast");
  toast.textContent = message;
  toast.className = "toast " + (kind || "");
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => toast.classList.add("hidden"), 3600);
}

function newClientRequestId() {
  state.clientRequestId = "ui-" + Date.now() + "-" + Math.random().toString(16).slice(2, 8);
}

function clearHighlights() {
  state.trace = null;
  if (state.session) {
    state.session.cursor = 0;
    state.session.pausedNodeId = "";
  }
  renderGraph();
  renderTrace();
  renderResult();
}
