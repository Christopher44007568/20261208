export class ApiError extends Error {
  constructor(message, { status = 0, code = 'NETWORK_ERROR', retryable = false, details = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.retryable = retryable;
    this.details = details;
  }
}

export class QueryBuilderApi {
  constructor(baseUrl = '', fetchImpl = globalThis.fetch) {
    this.baseUrl = baseUrl.replace(/\/$/, '');
    this.fetchImpl = typeof fetchImpl?.bind === 'function' ? fetchImpl.bind(globalThis) : fetchImpl;
  }

  async request(path, options = {}) {
    const { signal, ...fetchOptions } = options;
    let response;
    try {
      response = await this.fetchImpl(`${this.baseUrl}${path}`, {
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        ...fetchOptions,
        signal,
      });
    } catch (error) {
      if (error?.name === 'AbortError') throw error;
      throw new ApiError('无法连接本地 Go 接口桩，请确认服务已启动。', {
        status: 0, code: 'NETWORK_ERROR', retryable: true,
      });
    }

    let payload = null;
    try {
      payload = await response.json();
    } catch {
      payload = null;
    }

    if (!response.ok) {
      const error = payload?.error ?? payload?.detail ?? {};
      throw new ApiError(error.message ?? `接口返回 ${response.status}`, {
        status: response.status,
        code: error.code ?? `HTTP_${response.status}`,
        retryable: Boolean(error.retryable ?? response.status >= 500),
        details: payload,
      });
    }
    return payload;
  }

  health() {
    return this.request('/healthz');
  }

  getStubState() {
    return this.request('/api/stub').then((payload) => payload.data ?? payload);
  }

  setStubMode(mode) {
    return this.request('/api/stub/mode', {
      method: 'POST',
      body: JSON.stringify({ mode }),
    }).then((payload) => payload.data ?? payload);
  }

  evaluateBuilder(query, { signal, delayMs } = {}) {
    return this.request('/api/builder/evaluate', {
      method: 'POST',
      signal,
      body: JSON.stringify({ query, delayMs: delayMs ?? 650 }),
    });
  }

  listQueries({ signal } = {}) {
    return this.request('/api/queries', { signal });
  }

  saveQuery(payload, { signal } = {}) {
    return this.request('/api/queries', {
      method: 'POST',
      signal,
      body: JSON.stringify(payload),
    });
  }

  deleteQuery(id) {
    return this.request(`/api/queries/${encodeURIComponent(id)}`, { method: 'DELETE' });
  }
}
