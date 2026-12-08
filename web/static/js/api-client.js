export class ClipboardApi {
  constructor(baseUrl = '') {
    this.baseUrl = baseUrl.replace(/\/$/, '');
  }

  async request(path, options = {}) {
    const controller = new AbortController();
    const timeoutMs = options.timeoutMs || 15000;
    const timer = setTimeout(() => controller.abort(), timeoutMs);
    let response;
    try {
      response = await fetch(this.baseUrl + path, {
        ...options,
        headers: {
          ...(options.body ? { 'Content-Type': 'application/json' } : {}),
          ...(options.headers || {}),
        },
        signal: controller.signal,
      });
    } catch (error) {
      if (error.name === 'AbortError') {
        throw new Error('Go 协商服务请求超时');
      }
      throw error;
    } finally {
      clearTimeout(timer);
    }

    const text = await response.text();
    let data = {};
    if (text) {
      try {
        data = JSON.parse(text);
      } catch {
        data = { raw: text };
      }
    }
    if (!response.ok) {
      const message = data?.error?.message || `HTTP ${response.status}`;
      const error = new Error(message);
      error.status = response.status;
      error.response = data;
      throw error;
    }
    return data;
  }

  health() {
    return this.request('/api/health', { timeoutMs: 3000 });
  }

  create(input) {
    return this.request('/api/negotiations', { method: 'POST', body: JSON.stringify(input) }).then((data) => data.request);
  }

  list(hostSessionId) {
    const query = hostSessionId ? `?hostSessionId=${encodeURIComponent(hostSessionId)}` : '';
    return this.request(`/api/negotiations${query}`).then((data) => data.requests || []);
  }

  get(id) {
    return this.request(`/api/negotiations/${encodeURIComponent(id)}`).then((data) => data.request);
  }

  execute(id, input) {
    return this.request(`/api/negotiations/${encodeURIComponent(id)}/execute`, {
      method: 'POST',
      body: JSON.stringify(input || { items: [] }),
    }).then((data) => data.request);
  }

  deny(id, body = {}) {
    return this.request(`/api/negotiations/${encodeURIComponent(id)}/deny`, {
      method: 'POST',
      body: JSON.stringify(body),
    }).then((data) => data.request);
  }

  cancel(id, body = {}) {
    return this.request(`/api/negotiations/${encodeURIComponent(id)}/cancel`, {
      method: 'POST',
      body: JSON.stringify(body),
    }).then((data) => data.request);
  }

  retry(id) {
    return this.request(`/api/negotiations/${encodeURIComponent(id)}/retry`, {
      method: 'POST',
      body: JSON.stringify({}),
    }).then((data) => data.request);
  }

  getScenario() {
    return this.request('/api/scenario');
  }

  setScenario(scenario) {
    return this.request('/api/scenario', { method: 'POST', body: JSON.stringify(scenario) });
  }

  reset() {
    return this.request('/api/reset', { method: 'POST', body: '{}' });
  }
}
