import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  processEntries,
  createObserverStage,
  ObserverStageError,
} from '../src/pipeline.js';
import { CompatResizeObserver } from '../src/observer-wrapper.js';

function makeTarget() {
  return {
    rect: { top: 0, left: 0, width: 10, height: 10 },
    getBoundingClientRect() {
      return this.rect;
    },
  };
}

test('parallel entries all resolve through the observer stage', async () => {
  const stage = createObserverStage(
    (cb, opts) => new CompatResizeObserver(cb, { interval: 5, ...opts }),
    { timeoutMs: 500 }
  );
  const entries = [
    { id: 'a', source: 'entry-alpha', version: '1.0.0', target: makeTarget() },
    { id: 'b', source: 'entry-beta', version: '2.1.0', target: makeTarget() },
    { id: 'c', source: 'entry-gamma', version: '0.9.3', target: makeTarget() },
  ];
  const results = await processEntries(entries, [stage], { concurrency: 3 });
  assert.equal(results.length, 3);
  for (const result of results) {
    assert.equal(result.ok, true);
    assert.ok(Array.isArray(result.data.observation));
  }
  assert.deepEqual(
    results.map((r) => r.source),
    ['entry-alpha', 'entry-beta', 'entry-gamma']
  );
});

test('observer stage failure still locates source and version', async () => {
  const failingStage = () => {
    throw new Error('boom');
  };
  const entries = [
    { id: 'ok', source: 'entry-alpha', version: '1.0.0' },
    { id: 'bad', source: 'entry-beta', version: '2.1.0' },
    { source: 'entry-gamma' },
    {},
  ];
  const okStage = async (ctx) => ({ seen: true });
  const results = await processEntries(
    entries,
    [
      async (ctx) => {
        if (ctx.id === 'bad') return failingStage();
        if (ctx.id === 2) throw new Error('no version');
        if (ctx.id === 3) throw new Error('anonymous');
        return okStage(ctx);
      },
    ],
    { concurrency: 4 }
  );
  assert.equal(results[0].ok, true);
  assert.equal(results[1].ok, false);
  assert.equal(results[1].source, 'entry-beta');
  assert.equal(results[1].version, '2.1.0');
  assert.ok(results[1].error instanceof ObserverStageError);
  assert.match(results[1].error.message, /entry-beta@2\.1\.0/);

  assert.equal(results[2].ok, false);
  assert.equal(results[2].source, 'entry-gamma');
  assert.equal(results[2].version, 'unknown');

  assert.equal(results[3].ok, false);
  assert.equal(results[3].source, 'entry[3]');
  assert.equal(results[3].version, 'unknown');
});

test('observer stage rejects entries without a target with location info', async () => {
  const stage = createObserverStage(
    (cb, opts) => new CompatResizeObserver(cb, { interval: 5, ...opts }),
    { timeoutMs: 200 }
  );
  const entries = [{ id: 'x', source: 'entry-delta', version: '3.2.1' }];
  const results = await processEntries(entries, [stage]);
  assert.equal(results[0].ok, false);
  assert.equal(results[0].source, 'entry-delta');
  assert.equal(results[0].version, '3.2.1');
  assert.match(results[0].error.message, /no observable target/);
});
