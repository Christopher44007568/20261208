import test from 'node:test';
import assert from 'node:assert/strict';
import { TransitionOrchestrator } from './orchestrator.js';

class FakeEngine {
  constructor() {
    this.targets = [];
    this.paused = false;
    this.switches = [];
    this.resets = [];
    this.cancelledAutomation = 0;
  }
  setTarget(parameter, value) {
    this.targets.push({ parameter, value });
  }
  pause() { this.paused = true; }
  async resume() { this.paused = false; }
  async switchSource(id) {
    this.switches.push(id);
    this.cancelledAutomation += 1;
  }
  resetToDefaults(specs) { this.resets.push(specs); }
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

test('rapid drags coalesce to the latest target only', async () => {
  const engine = new FakeEngine();
  const orch = new TransitionOrchestrator(engine, { coalesceWindowMs: 20 });
  orch.setOwner('src-a');

  for (const value of [0.1, 0.2, 0.3, 0.4]) {
    orch.request('gain', value);
  }
  const staged = orch.getStaged('gain');
  assert.equal(staged.value, 0.4);
  assert.equal(staged.owner, 'src-a');

  await sleep(40);
  assert.deepEqual(engine.targets, [{ parameter: 'gain', value: 0.4 }]);
  assert.equal(orch.getStaged('gain'), null);
});

test('staged entries record their owning object', () => {
  const engine = new FakeEngine();
  const orch = new TransitionOrchestrator(engine);
  orch.setOwner('src-a');
  orch.request('pan', -0.5, 'src-a');

  const entry = orch.getStaged('pan');
  assert.equal(entry.owner, 'src-a');
  assert.equal(entry.parameter, 'pan');
  assert.equal(typeof entry.epoch, 'number');
  assert.equal(typeof entry.stagedAt, 'number');
});

test('pause holds staged automation and resume re-anchors from current params', async () => {
  const engine = new FakeEngine();
  const orch = new TransitionOrchestrator(engine, { coalesceWindowMs: 30 });
  orch.setOwner('src-a');
  orch.request('lowpass', 4000);

  orch.pause();
  assert.equal(engine.paused, true);
  await sleep(50);
  assert.equal(engine.targets.length, 0);
  assert.equal(orch.getStaged('lowpass').paused, true);

  await orch.resume();
  assert.equal(engine.paused, false);
  await sleep(10);
  assert.deepEqual(engine.targets, [{ parameter: 'lowpass', value: 4000 }]);
});

test('source switch drops old-owner staged entries and cancels automation', async () => {
  const engine = new FakeEngine();
  const orch = new TransitionOrchestrator(engine, { coalesceWindowMs: 40 });
  orch.setOwner('src-a');
  orch.request('gain', 0.2, 'src-a');
  orch.request('pan', 0.8, 'src-a');

  const defaults = { gain: { default: 0.6 }, pan: { default: 0 } };
  await orch.switchOwner('src-b', defaults);

  assert.equal(orch.owner, 'src-b');
  assert.deepEqual(engine.switches, ['src-b']);
  assert.equal(engine.cancelledAutomation, 1);
  assert.deepEqual(engine.resets, [defaults]);
  assert.equal(orch.snapshot().length, 0);

  await sleep(60);
  assert.equal(engine.targets.length, 0);
});

test('foreign-owner staged entries are never applied on flush', async () => {
  const engine = new FakeEngine();
  const orch = new TransitionOrchestrator(engine, { coalesceWindowMs: 15 });
  orch.setOwner('src-b');
  orch.request('gain', 0.9, 'src-a');

  await sleep(30);
  assert.equal(engine.targets.length, 0);
  assert.equal(orch.getStaged('gain'), null);
});

test('different parameters flush independently but each keeps latest value', async () => {
  const engine = new FakeEngine();
  const orch = new TransitionOrchestrator(engine, { coalesceWindowMs: 15 });
  orch.setOwner('src-a');
  orch.request('gain', 0.1);
  orch.request('gain', 0.5);
  orch.request('pan', -1);

  await sleep(30);
  assert.equal(engine.targets.length, 2);
  const gain = engine.targets.find((t) => t.parameter === 'gain');
  const pan = engine.targets.find((t) => t.parameter === 'pan');
  assert.equal(gain.value, 0.5);
  assert.equal(pan.value, -1);
});
