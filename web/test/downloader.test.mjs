import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createDownloader } from '../js/downloader.js';

function stubFetch(behavior) {
  const calls = [];
  const fetchImpl = async (url, init) => {
    const key = new URL(url).pathname.split('/').pop();
    const session = new URL(url).searchParams.get('session');
    calls.push({ key, session });
    const outcome = behavior(key, session, calls.length);
    if (outcome.throw) throw new Error(outcome.throw);
    return {
      ok: outcome.status >= 200 && outcome.status < 300,
      status: outcome.status,
      arrayBuffer: async () =>
        new Uint8Array([...Buffer.from(`bytes:${key}:${session}`)]).buffer,
    };
  };
  return { fetchImpl, calls };
}

test('downloader retries transient failures and records attempts',
  async () => {
    let attempts = 0;
    const { fetchImpl, calls } = stubFetch(() => {
      attempts += 1;
      return attempts <= 2 ? { status: 503 } : { status: 200 };
    });
    const downloader = createDownloader({
      fetch: fetchImpl, sleep: () => {}, maxAttempts: 4,
    });
    const result = await downloader.downloadOne(
      { key: 'a.png', session: 'sess-1' });
    assert.equal(result.attempts, 3);
    assert.equal(result.session, 'sess-1');
    assert.equal(calls.length, 3);
  });

test('retry exhaustion throws after the bounded attempt count', async () => {
  const { fetchImpl } = stubFetch(() => ({ status: 500 }));
  const downloader = createDownloader({
    fetch: fetchImpl, sleep: () => {}, maxAttempts: 3,
  });
  await assert.rejects(
    downloader.downloadOne({ key: 'a.png', session: 'sess-1' }),
    /status 500/,
  );
});

test('non-retryable status fails on the first attempt', async () => {
  const { fetchImpl, calls } = stubFetch(() => ({ status: 400 }));
  const downloader = createDownloader({
    fetch: fetchImpl, sleep: () => {}, maxAttempts: 4,
  });
  await assert.rejects(
    downloader.downloadOne({ key: 'a.png', session: 'sess-1' }));
  assert.equal(calls.length, 1);
});

test('concurrent downloads keep per-session isolation', async () => {
  const counters = new Map();
  const { fetchImpl } = stubFetch((key, session) => {
    const id = `${session}:${key}`;
    const seen = (counters.get(id) || 0) + 1;
    counters.set(id, seen);
    return { status: seen <= 2 ? 503 : 200 };
  });
  const downloader = createDownloader({
    fetch: fetchImpl, sleep: () => {}, maxAttempts: 5, concurrency: 4,
  });
  const tasks = ['A', 'B', 'C', 'D'].map((session) => ({
    key: 'shared.png', session: `sess-${session}`,
  }));
  const results = await downloader.downloadAll(tasks);
  assert.equal(results.length, 4);
  assert.ok(results.every((r) => r.attempts === 3));
  const sessions = new Set(results.map((r) => r.session));
  assert.equal(sessions.size, 4);
});

test('network errors are retried like HTTP failures', async () => {
  let attempts = 0;
  const { fetchImpl } = stubFetch(() => {
    attempts += 1;
    return attempts === 1
      ? { throw: 'socket hang up' }
      : { status: 200 };
  });
  const downloader = createDownloader({
    fetch: fetchImpl, sleep: () => {}, maxAttempts: 3,
  });
  const result = await downloader.downloadOne(
    { key: 'a.png', session: 'sess-net' });
  assert.equal(result.attempts, 2);
});
