import assert from "node:assert/strict";
import test from "node:test";
import {
  addCheckpoint,
  appendHistory,
  archiveTrace,
  describeEvent,
  makeEvent,
  makeTrace,
  sanitizeState,
  validationPayload,
} from "../web/js/model.js";

function sceneState(overrides = {}) {
  return {
    version: 1,
    layout: "standard",
    overlay: false,
    scrollTop: 0,
    scrollLeft: 0,
    inputs: {
      "customer-name": "林小满",
      "order-note": "棉绳包装",
      "gift-wrap": true,
      "card-secret": "TOPSECRET-987",
      cardSecret: "TOPSECRET-987",
      token: "abc",
    },
    ...overrides,
  };
}

test("state sanitization never persists sensitive input names or values", () => {
  const state = sanitizeState(sceneState());
  assert.deepEqual(Object.keys(state.inputs).sort(), [
    "customer-name",
    "gift-wrap",
    "order-note",
  ]);
  const serialized = JSON.stringify(state);
  assert.equal(serialized.includes("TOPSECRET"), false);
  assert.equal(serialized.includes("cardSecret"), false);
  assert.equal(serialized.includes("abc"), false);
});

test("sensitive events discard key, code, and payload fields", () => {
  const event = makeEvent({
    type: "keyboard",
    targetId: "card-secret",
    targetVersion: 2,
    sensitive: true,
    key: "T",
    code: "KeyT",
    value: "TOPSECRET",
    stateAfter: sceneState({ version: 2 }),
  }, { seq: 4, version: 2 });
  assert.equal(event.sensitive, true);
  assert.equal(event.redacted, true);
  assert.equal("key" in event, false);
  assert.equal("code" in event, false);
  assert.equal("value" in event, false);
  assert.equal(JSON.stringify(event).includes("TOPSECRET"), false);
  assert.match(describeEvent(event).primary, /敏感输入内容已排除/);
});

test("checkpoints retain safe state and every event index is addressable", () => {
  const state = sanitizeState(sceneState());
  const trace = makeTrace(state);
  assert.equal(trace.checkpoints.length, 1);
  assert.equal(trace.checkpoints[0].eventIndex, -1);
  trace.events.push(makeEvent({ type: "pointerdown", targetId: "offer-button" }, { seq: 1, version: 1 }));
  const checkpoint = addCheckpoint(trace, 0, state, "manual");
  assert.equal(checkpoint.eventIndex, 0);
  assert.equal(checkpoint.state.inputs["card-secret"], undefined);
  assert.equal(trace.checkpoints.length, 2);
});

test("archiving keeps old trace for branch history without sharing arrays", () => {
  const trace = makeTrace(sceneState());
  trace.events.push(makeEvent({ type: "keyboard", key: "a", targetId: "customer-name" }, { seq: 1, version: 1 }));
  const archived = archiveTrace(trace, "branched");
  assert.equal(archived.status, "branched");
  trace.events.push(makeEvent({ type: "click", targetId: "submit-order" }, { seq: 2, version: 1 }));
  assert.equal(archived.events.length, 1);
  const history = appendHistory([], archived);
  assert.equal(history.length, 1);
  assert.equal(history[0].id, trace.id);
});

test("validation payload sends only replay-safe metadata", () => {
  const trace = makeTrace(sceneState());
  trace.events.push(makeEvent({
    type: "keyboard",
    targetId: "card-secret",
    sensitive: true,
    key: "TOPSECRET",
    code: "KeyS",
    stateAfter: sceneState(),
  }, { seq: 1, version: 1 }));
  const payload = validationPayload(trace);
  assert.equal(payload.events.length, 1);
  assert.equal(payload.events[0].sensitive, true);
  assert.equal("key" in payload.events[0], false);
  assert.equal(JSON.stringify(payload).includes("TOPSECRET"), false);
  assert.equal(payload.checkpoints.length, 1);
});
