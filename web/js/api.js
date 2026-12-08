export class ApiError extends Error {
  constructor(message, status, code) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

async function request(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: {
      Accept: "application/json",
      ...(options.body ? { "Content-Type": "application/json" } : {}),
      ...(options.headers || {}),
    },
  });
  let payload = null;
  const text = await response.text();
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = { status: "error", error: { message: text } };
    }
  }
  if (!response.ok) {
    const error = payload && payload.error ? payload.error : {};
    throw new ApiError(error.message || `请求失败 (${response.status})`, response.status, error.code || "http_error");
  }
  return payload;
}

export const api = {
  health() {
    return request("/api/health");
  },
  versions() {
    return request("/api/versions");
  },
  compare(payload, signal) {
    return request("/api/simulator/compare", {
      method: "POST",
      body: JSON.stringify(payload),
      signal,
    });
  },
  simLog() {
    return request("/api/simulator/log");
  },
  resetSimLog() {
    return request("/api/simulator/reset-log", { method: "POST" });
  },
  notes(left, right) {
    return request(`/api/notes?left=${encodeURIComponent(left)}&right=${encodeURIComponent(right)}`);
  },
  allNotes() {
    return request("/api/notes/all");
  },
  batchNotes(payload) {
    return request("/api/notes/batch", { method: "POST", body: JSON.stringify(payload) });
  },
  deleteNote(id) {
    return request(`/api/notes/${encodeURIComponent(id)}`, { method: "DELETE" });
  },
  layout(left, right) {
    return request(`/api/layout?left=${encodeURIComponent(left)}&right=${encodeURIComponent(right)}`);
  },
  putLayout(payload) {
    return request("/api/layout", { method: "PUT", body: JSON.stringify(payload) });
  },
  views() {
    return request("/api/views");
  },
  createView(payload) {
    return request("/api/views", { method: "POST", body: JSON.stringify(payload) });
  },
  deleteView(id) {
    return request(`/api/views/${encodeURIComponent(id)}`, { method: "DELETE" });
  },
  async exportDiff(query, format) {
    const params = new URLSearchParams(query);
    params.set("format", format);
    const response = await fetch(`/api/export/diff?${params.toString()}`);
    if (!response.ok) {
      let payload = null;
      try {
        payload = await response.json();
      } catch {
        payload = null;
      }
      const message = payload && payload.error ? payload.error.message : `导出失败 (${response.status})`;
      throw new ApiError(message, response.status, "export_failed");
    }
    const disposition = response.headers.get("Content-Disposition") || "";
    const match = disposition.match(/filename="([^"]+)"/);
    const filename = match ? match[1] : `diff-export.${format}`;
    const blob = await response.blob();
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = filename;
    document.body.append(anchor);
    anchor.click();
    anchor.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    return { filename, size: blob.size };
  },
};

export function newRequestId(prefix = "req") {
  const random = crypto.getRandomValues(new Uint32Array(2));
  return `${prefix}-${Date.now()}-${random[0].toString(16)}${random[1].toString(16)}`;
}
