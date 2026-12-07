// Retry downloader used for local offline-export testing against the Go mock
// API. Each task carries its own session id so concurrent downloads have
// fully isolated failure/retry state on the server.

export class DownloadError extends Error {
  constructor(message, details = {}) {
    super(message);
    this.name = 'DownloadError';
    this.details = details;
  }
}

export function createDownloader(options = {}) {
  const fetchImpl = options.fetch || globalThis.fetch;
  const sleep = options.sleep ||
    ((ms) => new Promise((resolve) => setTimeout(resolve, ms)));
  const config = {
    baseUrl: (options.baseUrl || 'http://127.0.0.1:8787').replace(/\/$/, ''),
    maxAttempts: options.maxAttempts ?? 5,
    baseDelayMs: options.baseDelayMs ?? 50,
    maxDelayMs: options.maxDelayMs ?? 1000,
    concurrency: options.concurrency ?? 4,
    retryStatuses: new Set(options.retryStatuses || [429, 500, 502, 503, 504]),
  };

  async function downloadOne(task) {
    const session = task.session;
    const url = `${config.baseUrl}/download/${encodeURIComponent(task.key)}` +
      `?session=${encodeURIComponent(session)}`;
    let lastError = null;

    for (let attempt = 1; attempt <= config.maxAttempts; attempt++) {
      try {
        const response = await fetchImpl(url, {
          headers: { 'X-Session': session },
          signal: task.signal,
        });
        if (!response.ok) {
          lastError = new DownloadError(
            `status ${response.status} for ${task.key}`,
            { status: response.status, attempt, session });
          if (!config.retryStatuses.has(response.status)) {
            throw lastError;
          }
        } else {
          const bytes = new Uint8Array(await response.arrayBuffer());
          return {
            key: task.key,
            session,
            attempts: attempt,
            bytes,
          };
        }
      } catch (err) {
        if (err instanceof DownloadError && err.details?.status &&
            !config.retryStatuses.has(err.details.status)) {
          throw err;
        }
        lastError = err instanceof DownloadError ? err :
          new DownloadError(`network error for ${task.key}: ${err.message}`,
            { attempt, session, cause: err.message });
        if (err.name === 'AbortError') throw err;
      }
      if (attempt < config.maxAttempts) {
        await sleep(backoffMs(config, attempt));
      }
    }
    throw lastError || new DownloadError(`download failed: ${task.key}`);
  }

  async function downloadAll(tasks) {
    const queue = [...tasks];
    const results = [];
    const workers = Array.from(
      { length: Math.min(config.concurrency, queue.length || 1) },
      async () => {
        while (queue.length) {
          const task = queue.shift();
          results.push(await downloadOne(task));
        }
      });
    await Promise.all(workers);
    return results;
  }

  return { downloadOne, downloadAll, config };
}

function backoffMs(config, attempt) {
  const expo = Math.min(
    config.maxDelayMs,
    config.baseDelayMs * 2 ** (attempt - 1),
  );
  const jitter = Math.floor(Math.random() * (expo / 2 + 1));
  return Math.floor(expo / 2) + jitter;
}

// configureScenario registers a failure scenario on the Go mock API.
export async function configureScenario(baseUrl, scenario, fetchImpl) {
  const fetchApi = fetchImpl || globalThis.fetch;
  const response = await fetchApi(`${baseUrl.replace(/\/$/, '')}/api/scenarios`,
    {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(scenario),
    });
  if (!response.ok) {
    throw new DownloadError(
      `scenario registration failed: ${response.status}`);
  }
  return response.json();
}

export async function resetSession(baseUrl, session, fetchImpl) {
  const fetchApi = fetchImpl || globalThis.fetch;
  const response = await fetchApi(
    `${baseUrl.replace(/\/$/, '')}/api/sessions/${encodeURIComponent(session)}/reset`,
  );
  if (!response.ok) {
    throw new DownloadError(`session reset failed: ${response.status}`);
  }
  return response.json();
}
