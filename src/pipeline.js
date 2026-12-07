// Parallel entry-point processing pipeline. Entries from different
// sources are processed concurrently; when the observer stage fails for
// an entry, the failure still carries the input source and version so
// the caller can locate where the bad input came from.

export class ObserverStageError extends Error {
  constructor(message, context, cause) {
    super(message, cause !== undefined ? { cause } : undefined);
    this.name = 'ObserverStageError';
    this.stage = 'observer';
    this.source = context.source;
    this.version = context.version;
    this.entryId = context.id;
  }
}

function locateInput(entry, index) {
  const source =
    entry && entry.source !== undefined && entry.source !== null
      ? String(entry.source)
      : `entry[${index}]`;
  const version =
    entry && entry.version !== undefined && entry.version !== null
      ? String(entry.version)
      : 'unknown';
  const id = entry && entry.id !== undefined ? entry.id : index;
  return { source, version, id };
}

async function runEntry(entry, index, stages) {
  const location = locateInput(entry, index);
  let context = { ...location, entry };
  for (const stage of stages) {
    try {
      context = { ...context, ...(await stage(context)) };
    } catch (err) {
      if (err instanceof ObserverStageError) throw err;
      const wrapped = new ObserverStageError(
        `observer stage failed for ${location.source}@${location.version}: ${
          err && err.message ? err.message : String(err)
        }`,
        location,
        err
      );
      throw wrapped;
    }
  }
  return context;
}

// Processes every entry in parallel. Never rejects: each result is
// either { ok: true, source, version, data } or
// { ok: false, source, version, error } so a failed observer stage can
// always be traced back to its input origin.
export async function processEntries(entries, stages, options) {
  const list = Array.isArray(entries) ? entries : [];
  const stageList = Array.isArray(stages) ? stages : [stages];
  const limit = Math.max(1, (options && options.concurrency) || list.length || 1);
  const results = new Array(list.length);
  let cursor = 0;

  async function worker() {
    while (true) {
      const index = cursor;
      cursor += 1;
      if (index >= list.length) return;
      try {
        const data = await runEntry(list[index], index, stageList);
        results[index] = {
          ok: true,
          source: data.source,
          version: data.version,
          data,
        };
      } catch (err) {
        const location = locateInput(list[index], index);
        results[index] = {
          ok: false,
          source: err && err.source !== undefined ? err.source : location.source,
          version: err && err.version !== undefined ? err.version : location.version,
          error: err,
        };
      }
    }
  }

  const workers = [];
  for (let i = 0; i < Math.min(limit, list.length); i += 1) {
    workers.push(worker());
  }
  await Promise.all(workers);
  return results;
}

// Convenience: build an observer stage that wires each entry's target
// into the compat wrapper and resolves with the first callback payload.
export function createObserverStage(factory, options) {
  const timeoutMs = (options && options.timeoutMs) || 1000;
  return (context) =>
    new Promise((resolve, reject) => {
      const entry = context.entry || {};
      if (!entry.target) {
        reject(new Error('entry has no observable target'));
        return;
      }
      let settled = false;
      const timer = setTimeout(() => {
        if (settled) return;
        settled = true;
        observer.destroy();
        reject(new Error(`observer timed out after ${timeoutMs}ms`));
      }, timeoutMs);
      if (timer && typeof timer.unref === 'function') timer.unref();
      const observer = factory((entries) => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        observer.destroy();
        resolve({ observation: entries });
      }, entry.observerOptions);
      try {
        observer.observe(entry.target);
      } catch (err) {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        observer.destroy();
        reject(err);
      }
    });
}
