// ApiClient talks to the Go proxy. Every call records its response time,
// including failures and timeouts, so the lab can compare modes honestly.

export class ApiClient {
  constructor(base = "", env = globalThis) {
    this.base = base;
    this.env = env;
    this.history = [];
  }

  async setMode(mode) {
    const res = await this._fetch("/api/proxy/mode", {
      method: "POST",
      body: JSON.stringify({ mode }),
      headers: { "Content-Type": "application/json" },
    });
    return res;
  }

  async getMode() {
    const res = await this._fetch("/api/proxy/mode");
    return res.body?.mode;
  }

  async metrics() {
    const res = await this._fetch("/api/proxy/metrics");
    return res.body;
  }

  // callUpstream exercises the proxied interface under the current mode.
  async callUpstream(path = "/api/upstream/orders") {
    const start = this.env.performance?.now
      ? this.env.performance.now()
      : Date.now();
    const record = { path, at: new Date().toISOString(), mode: null, ok: false, timedOut: false, status: 0, responseTimeMs: 0, error: null };
    try {
      const controller = new this.env.AbortController();
      const timer = this.env.setTimeout?.(() => controller.abort(), 5000);
      let res;
      try {
        res = await this.env.fetch(`${this.base}${path}`, { signal: controller.signal });
      } finally {
        if (timer) {
          this.env.clearTimeout(timer);
        }
      }
      record.status = res.status;
      record.mode = res.headers.get("X-Proxy-Mode");
      const body = await res.json().catch(() => null);
      record.responseTimeMs = this._elapsed(start);
      record.ok = res.ok;
      record.timedOut = res.status === 504;
      record.body = body;
      if (!res.ok) {
        record.error = body?.error || `HTTP ${res.status}`;
      }
    } catch (err) {
      record.responseTimeMs = this._elapsed(start);
      record.timedOut = err?.name === "AbortError";
      record.error = record.timedOut ? "client timeout" : String(err?.message || err);
    }
    this.history.push(record);
    if (this.history.length > 50) {
      this.history.shift();
    }
    return record;
  }

  async _fetch(path, options = {}) {
    const start = this.env.performance?.now ? this.env.performance.now() : Date.now();
    const res = await this.env.fetch(`${this.base}${path}`, options);
    const body = await res.json().catch(() => null);
    return {
      status: res.status,
      ok: res.ok,
      body,
      responseTimeMs: this._elapsed(start),
    };
  }

  _elapsed(start) {
    const end = this.env.performance?.now ? this.env.performance.now() : Date.now();
    return Math.round(end - start);
  }
}
