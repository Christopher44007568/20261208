"use strict";

const API = "/api";

const state = {
  records: [],
  selectedId: null,
  canvasRecord: null,
  scale: 1,
  tx: 0,
  ty: 0,
};

const $ = (id) => document.getElementById(id);

async function apiJSON(path, options = {}) {
  let resp;
  try {
    resp = await fetch(API + path, options);
  } catch (networkErr) {
    const err = new Error("无法连接本地清洗服务（服务故障）");
    err.code = "network_unavailable";
    throw err;
  }
  let env = null;
  try {
    env = await resp.json();
  } catch (_) {
    const err = new Error("服务返回了无法解析的响应");
    err.code = "service_fault";
    err.status = resp.status;
    throw err;
  }
  // Distinguish "no record" (404/not_found) from a backend fault (5xx).
  if (!resp.ok) {
    const err = new Error(env.error || `请求失败 (${resp.status})`);
    err.code = env.code || "service_fault";
    err.status = resp.status;
    err.env = env;
    throw err;
  }
  return env;
}

function showToast(message, isError = false) {
  const toast = $("toast");
  toast.textContent = message;
  toast.className = isError ? "toast error" : "toast";
  toast.hidden = false;
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => { toast.hidden = true; }, 3200);
}

function statusBadge(status) {
  const map = {
    sanitized_pending_confirmation: ["pending", "待用户确认"],
    confirmed: ["confirmed", "已确认放行"],
    canceled: ["canceled", "已取消（占位）"],
    rejected: ["rejected", "结构不合格"],
  };
  const [cls, label] = map[status] || ["pending", status];
  return `<span class="badge ${cls}">${label}</span>`;
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}
