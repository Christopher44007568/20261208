// StagingClient maps the lab's "work in progress" onto Go-backed staging
// records. Every record carries a task identity; when the source object is
// deleted the record is retained as orphaned and can be resumed later.

export class StagingClient {
  constructor(base = "", env = globalThis) {
    this.base = base;
    this.env = env;
  }

  async list() {
    const res = await this.env.fetch(`${this.base}/api/staging`);
    const body = await res.json();
    return body.records ?? [];
  }

  async create({ taskId, sourceId, payload }) {
    const res = await this.env.fetch(`${this.base}/api/staging`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ taskId, sourceId, payload }),
    });
    return this._unwrap(res);
  }

  async get(taskId) {
    const res = await this.env.fetch(`${this.base}/api/staging/${encodeURIComponent(taskId)}`);
    return this._unwrap(res);
  }

  async update(taskId, patch) {
    const res = await this.env.fetch(`${this.base}/api/staging/${encodeURIComponent(taskId)}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(patch),
    });
    return this._unwrap(res);
  }

  async markSourceDeleted(sourceId) {
    const res = await this.env.fetch(
      `${this.base}/api/sources/${encodeURIComponent(sourceId)}/deleted`,
      { method: "POST" },
    );
    return this._unwrap(res);
  }

  async resume(taskId) {
    const res = await this.env.fetch(
      `${this.base}/api/staging/${encodeURIComponent(taskId)}/resume`,
      { method: "POST" },
    );
    return this._unwrap(res);
  }

  async submit(taskId) {
    const res = await this.env.fetch(
      `${this.base}/api/staging/${encodeURIComponent(taskId)}/submit`,
      { method: "POST" },
    );
    return this._unwrap(res);
  }

  async _unwrap(res) {
    const body = await res.json().catch(() => null);
    if (!res.ok) {
      const err = new Error(body?.error || `HTTP ${res.status}`);
      err.status = res.status;
      err.body = body;
      throw err;
    }
    return body;
  }
}

// makeTaskId builds a stable, readable task identity from a source object.
export function makeTaskId(sourceId) {
  const rand = Math.random().toString(36).slice(2, 8);
  return `task-${sourceId}-${Date.now().toString(36)}-${rand}`;
}
