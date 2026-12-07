// Thin client for the local Go debug service. Every rejection carries the
// server-provided reason so the UI can show an explainable message.
export class ApiClient {
  constructor(baseUrl = '') {
    this.baseUrl = baseUrl;
  }

  async _get(path) {
    let response;
    try {
      response = await fetch(this.baseUrl + path);
    } catch (cause) {
      throw new Error(`本地服务不可达：${cause.message}`);
    }

    let payload = null;
    try {
      payload = await response.json();
    } catch {
      // Non-JSON response; fall through to status-based error.
    }

    if (!response.ok) {
      const reason = payload?.error?.message ?? `HTTP ${response.status}`;
      const code = payload?.error?.code ?? 'http_error';
      const error = new Error(reason);
      error.code = code;
      throw error;
    }
    return payload;
  }

  fetchTransitions(version) {
    return this._get(`/api/transitions?version=${encodeURIComponent(version)}`);
  }

  fetchSources() {
    return this._get('/api/sources');
  }

  fetchProcessingModule(scenario = 'ok') {
    return this._get(`/api/processing-module?scenario=${encodeURIComponent(scenario)}`);
  }
}
