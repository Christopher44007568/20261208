// api.js is the thin client for the local Go request proxy. The proxy returns
// a directly-renderable payload; this module only encodes requests and turns
// HTTP/error bodies into a ProxyError carrying a renderable Chinese reason.

export class ProxyError extends Error {
  constructor({ status = 0, code = 'network_error', reason = '请求代理不可达', source = 'facet-proxy', requestId = '', retryable = false, details = null } = {}) {
    super(reason);
    this.name = 'ProxyError';
    this.status = status;
    this.code = code;
    this.reason = reason;
    this.source = source;
    this.requestId = requestId;
    this.retryable = retryable;
    this.details = details;
  }
}

// buildExploreUrl encodes conditions as repeated c=facet.value.mode tokens.
// Exported for Node tests.
export function buildExploreUrl({ conditions = [], fault = '' } = {}) {
  const params = new URLSearchParams();
  for (const c of conditions) {
    params.append('c', `${c.facetKey}.${c.value}.${c.mode}`);
  }
  if (fault) {
    params.set('fault', fault);
  }
  const query = params.toString();
  return `/api/explore${query ? `?${query}` : ''}`;
}

export async function fetchExplore({ conditions = [], fault = '' } = {}, { signal } = {}) {
  let response;
  try {
    response = await fetch(buildExploreUrl({ conditions, fault }), {
      method: 'GET',
      headers: { Accept: 'application/json' },
      signal,
    });
  } catch (err) {
    if (err?.name === 'AbortError') {
      throw err;
    }
    throw new ProxyError({
      code: 'proxy_unreachable',
      reason: `无法连接 Go 请求代理（${err?.message || 'network error'}）。请先运行 go run ./cmd/facetproxy 并确认地址可访问。`,
      retryable: true,
    });
  }

  let data = null;
  try {
    data = await response.json();
  } catch {
    throw new ProxyError({
      status: response.status,
      code: 'bad_response',
      reason: `代理返回了无法解析的响应（HTTP ${response.status}），未下发可渲染载荷。`,
      retryable: response.status >= 500,
    });
  }

  if (!response.ok || data?.ok === false) {
    const e = data?.error || {};
    throw new ProxyError({
      status: response.status,
      code: e.code || `http_${response.status}`,
      reason: e.reason || e.message || `请求代理返回异常（HTTP ${response.status}）。`,
      source: e.source || 'facet-proxy',
      requestId: data?.requestId || '',
      retryable: Boolean(e.retryable),
      details: e.details || null,
    });
  }
  return data;
}
