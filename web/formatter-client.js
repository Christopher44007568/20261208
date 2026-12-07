// Client for the local Go "regional phone input formatter" API. Every job
// carries its edit provenance (source + raw input + caret) so that an
// aborted job still reports where formatting stopped.

export const Mode = Object.freeze({
  ONLINE: 'online',
  OFFLINE: 'offline',
  TIMEOUT: 'timeout',
});

const REQUEST_TIMEOUT_MS = 4000;

export class FormatterError extends Error {
  constructor(message, kind, job) {
    super(message);
    this.name = 'FormatterError';
    this.kind = kind; // 'offline' | 'timeout' | 'aborted' | 'network'
    this.job = job;
  }
}

let jobSeq = 0;

export class RemoteFormatter {
  constructor(baseUrl = '') {
    this.baseUrl = baseUrl;
    this.mode = Mode.ONLINE;
    // Pending and canceled jobs are retained on purpose: the widget must
    // keep the diff source and unprocessed positions after cancellation.
    this.jobs = [];
    this.active = new Map(); // jobId -> { controller, job }
  }

  setMode(mode) {
    if (!Object.values(Mode).includes(mode)) {
      throw new Error(`unknown formatter mode ${mode}`);
    }
    this.mode = mode;
  }

  // Build the canonical request record. caret === undefined means absent
  // and is omitted from JSON, while an explicit caret of 0 is preserved.
  buildJob(region, rawText, caret, source) {
    const job = {
      id: ++jobSeq,
      region,
      rawText,
      source,
      status: 'queued',
      startedAt: Date.now(),
      finishedAt: null,
      result: null,
      error: null,
    };
    if (caret !== undefined && caret !== null) job.caret = caret;
    this.jobs.push(job);
    return job;
  }

  async setServerMode(mode) {
    const response = await fetch(`${this.baseUrl}/api/mode`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ mode }),
    });
    if (!response.ok) throw new FormatterError(`mode switch failed: ${response.status}`, 'network', null);
  }

  // Submit one formatting job. The returned promise resolves with the API
  // result or rejects with a FormatterError whose .job retains provenance.
  async submit(job) {
    if (!this.baseUrl) {
      job.status = 'local-only';
      job.finishedAt = Date.now();
      const error = new FormatterError('no formatter API configured', 'network', job);
      job.error = { kind: error.kind, message: error.message };
      throw error;
    }
    const controller = new AbortController();
    const timer = this.mode === Mode.TIMEOUT ? setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS) : null;
    this.active.set(job.id, { controller, job });
    job.status = 'running';

    const payload = { region: job.region, rawText: job.rawText, source: job.source };
    if ('caret' in job) payload.caret = job.caret;

    try {
      const response = await fetch(`${this.baseUrl}/api/format`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Formatter-Mode': this.mode },
        body: JSON.stringify(payload),
        signal: controller.signal,
      });
      if (response.status === 503) {
        throw new FormatterError('formatter interface is offline', 'offline', job);
      }
      if (!response.ok) {
        throw new FormatterError(`formatter HTTP ${response.status}`, 'network', job);
      }
      const result = await response.json();
      job.status = 'succeeded';
      job.result = result;
      job.finishedAt = Date.now();
      return result;
    } catch (err) {
      return this.#fail(job, err);
    } finally {
      if (timer) clearTimeout(timer);
      this.active.delete(job.id);
      job.finishedAt = job.finishedAt ?? Date.now();
    }
  }

  #fail(job, err) {
    if (err instanceof FormatterError) {
      job.status = err.kind === 'offline' ? 'failed-offline' : 'failed';
      job.error = { kind: err.kind, message: err.message };
      throw err;
    }
    const kind = err.name === 'AbortError' ? (this.mode === Mode.TIMEOUT ? 'timeout' : 'aborted') : 'network';
    job.status = kind === 'timeout' ? 'timed-out' : kind === 'aborted' ? 'canceled' : 'failed';
    job.error = { kind, message: err.message };
    // Provenance stays on the job: the widget can show which edit source
    // and which raw positions were never processed by the server.
    const wrapped = new FormatterError(`formatter ${kind}`, kind, job);
    throw wrapped;
  }

  // Cancel a running job. The job record (with source and raw input) is
  // retained; callers can inspect unprocessed positions from local output.
  cancel(jobId) {
    const entry = this.active.get(jobId);
    if (!entry) return false;
    entry.controller.abort();
    return true;
  }

  canceledJobs() {
    return this.jobs.filter((job) => job.status === 'canceled' || job.status === 'timed-out');
  }
}
