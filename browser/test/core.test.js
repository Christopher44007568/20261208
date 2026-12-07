import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  fnv1aHex,
  locationHash,
  attributionKey,
  physicalKey,
} from '../src/schema.js';
import { RefRegistry } from '../src/registry.js';
import { WorkerEpochManager } from '../src/epochs.js';
import { makeRecord } from './helpers.js';

test('fnv1a is deterministic across processes', () => {
  assert.equal(fnv1aHex('same-input'), fnv1aHex('same-input'));
  assert.notEqual(fnv1aHex('a'), fnv1aHex('b'));
  assert.match(fnv1aHex('x'), /^[0-9a-f]{8}$/);
});

test('location hash is stable even with partial location data', () => {
  const partial = { file: 'src/x.js' };
  assert.equal(locationHash(partial), locationHash({ ...partial }));
  assert.notEqual(locationHash({}), locationHash(partial));
});

test('attribution key groups by site, task and unload phase', () => {
  const first = makeRecord();
  const remount = makeRecord({ instanceId: 'instance-2' });
  assert.equal(attributionKey(first), attributionKey(remount));

  const otherPhase = makeRecord({ unloadPhase: 'route-leave' });
  assert.notEqual(attributionKey(first), attributionKey(otherPhase));

  const otherTask = makeRecord({ taskId: 'task-2' });
  assert.notEqual(attributionKey(first), attributionKey(otherTask));
});

test('physical key distinguishes capture flag and targets', () => {
  const bubble = makeRecord();
  const capture = makeRecord({ capture: true });
  assert.notEqual(physicalKey(bubble), physicalKey(capture));
  assert.equal(
    physicalKey(bubble),
    physicalKey(makeRecord({ instanceId: 'z', listenerKey: bubble.listenerKey })),
  );
});

test('registry ref counts shared listeners across instances', () => {
  const registry = new RefRegistry();
  const shared = makeRecord({ listenerKey: 'fn:shared' });
  assert.equal(registry.add(shared), true);
  assert.equal(registry.add({ ...shared, instanceId: 'instance-2' }), true);
  assert.equal(registry.add(shared), false); // same owner, no new attachment
  assert.equal(registry.activeCount(), 1);

  const firstRelease = registry.remove(shared);
  assert.equal(firstRelease.fullyReleased, false);
  assert.equal(firstRelease.remaining, 1);
  assert.equal(registry.retainedByOthers(shared), true);

  const lastRelease = registry.remove({ ...shared, instanceId: 'instance-2' });
  assert.equal(lastRelease.fullyReleased, true);
  assert.equal(registry.activeCount(), 0);
});

test('purgeTaskOwners keeps listeners still owned by other tasks', () => {
  const registry = new RefRegistry();
  const shared = makeRecord({ listenerKey: 'fn:shared' });
  registry.add(shared);
  registry.add({ ...shared, taskId: 'task-2', instanceId: 'instance-9' });
  registry.purgeTaskOwners('task-1');
  assert.equal(registry.activeCount(), 1);
  const owners = Array.from(registry.get(shared).owners.keys());
  assert.deepEqual(owners, ['instance-9']);
});

test('worker epochs reject stale generations', () => {
  const epochs = new WorkerEpochManager();
  const first = epochs.register('w1');
  assert.equal(epochs.isCurrent('w1', first), true);
  epochs.terminate('w1');
  assert.equal(epochs.isTerminated('w1'), true);
  assert.equal(epochs.isCurrent('w1', first), false);

  const second = epochs.register('w1');
  assert.notEqual(first, second);
  assert.equal(epochs.isCurrent('w1', first), false);
  assert.equal(epochs.isCurrent('w1', second), true);
  assert.equal(epochs.isKnown('ghost'), false);
});
