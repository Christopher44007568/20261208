import test from "node:test";
import assert from "node:assert/strict";
import {
  LongTaskAttributor,
  formatPhaseDuration,
  UNCOLLECTED,
} from "./longtask-attributor.js";

function makeAttributor(overrides = {}) {
  let tick = 1000;
  const sent = [];
  const attributor = new LongTaskAttributor({
    now: () => tick,
    transport: async (report) => {
      sent.push(report);
      return { receiptId: `r-${sent.length}` };
    },
    ...overrides,
  });
  return {
    attributor,
    sent,
    advance: (ms) => {
      tick += ms;
    },
  };
}

test("records interaction, route and component markers at task start", () => {
  const { attributor } = makeAttributor();
  const id = attributor.beginTask({
    interaction: "click",
    route: "/checkout",
    component: "PayButton",
  });
  const view = attributor.taskView(id);
  assert.deepEqual(view.markers, {
    interaction: "click",
    route: "/checkout",
    component: "PayButton",
  });
});

test("splits a long task into viewable phases", () => {
  const { attributor, advance } = makeAttributor();
  const id = attributor.beginTask({ interaction: "click" });
  attributor.beginPhase(id, "fetch");
  advance(120);
  attributor.beginPhase(id, "render"); // auto-closes "fetch"
  advance(80);
  attributor.endTask(id);
  const view = attributor.taskView(id);
  assert.deepEqual(
    view.phases.map((p) => [p.name, p.durationMs]),
    [
      ["fetch", 120],
      ["render", 80],
    ],
  );
});

test("paused sampling drops old events instead of writing them", () => {
  const { attributor } = makeAttributor();
  assert.equal(attributor.sample({ type: "longtask" }), true);
  attributor.pause();
  assert.equal(attributor.sample({ type: "longtask" }), false);
  assert.equal(attributor.buildReport().events.length, 1);
});

test("session switch creates a new identity and isolates old events", () => {
  const { attributor } = makeAttributor();
  const oldSession = attributor.sessionId;
  attributor.sample({ type: "before-switch" });
  const newSession = attributor.switchSession();
  assert.notEqual(newSession, oldSession);
  // Stale event tagged with the old identity must not enter current attribution.
  assert.equal(attributor.sample({ type: "stale", sessionId: oldSession }), false);
  assert.equal(attributor.sample({ type: "fresh" }), true);
  const report = attributor.buildReport();
  assert.equal(report.sessionId, newSession);
  assert.deepEqual(
    report.events.map((e) => e.type),
    ["fresh"],
  );
});

test("real zero duration is displayed separately from uncollected", () => {
  const { attributor } = makeAttributor();
  const id = attributor.beginTask({});
  attributor.beginPhase(id, "instant");
  attributor.endPhase(id); // same tick -> real 0ms
  attributor.beginPhase(id, "never-closed");
  const view = attributor.taskView(id);
  assert.equal(view.phases[0].durationMs, 0);
  assert.equal(view.phases[0].display, "0ms");
  assert.equal(view.phases[1].durationMs, UNCOLLECTED);
  assert.equal(view.phases[1].display, "未采集");
  assert.equal(formatPhaseDuration({ durationMs: 0 }), "0ms");
  assert.equal(formatPhaseDuration({ durationMs: null }), "未采集");
});

test("cancel tears down temporary handles and listeners", () => {
  const { attributor } = makeAttributor();
  const id = attributor.beginTask({});
  let cleared = 0;
  let detached = 0;
  attributor.addTempHandle(id, { clear: () => cleared++ });
  attributor.addTempHandle(id, { disconnect: () => cleared++ });
  const target = {
    addEventListener: () => {},
    removeEventListener: () => detached++,
  };
  attributor.addListener(id, target, "click", () => {});
  assert.equal(attributor.cancel(id), true);
  assert.equal(cleared, 2);
  assert.equal(detached, 1);
  assert.equal(attributor.taskView(id).status, "cancelled");
});

test("repeated same-kind action stays unconfirmed until receipt arrives", async () => {
  let release;
  const gate = new Promise((resolve) => {
    release = resolve;
  });
  let calls = 0;
  const attributor = new LongTaskAttributor({
    transport: async () => {
      calls++;
      await gate;
      return { receiptId: "r-1" };
    },
  });

  const first = attributor.performAction("save", { a: 1 });
  const second = await attributor.performAction("save", { a: 1 });
  assert.equal(attributor.actionStatus("save"), "unconfirmed");
  assert.equal(calls, 1, "duplicate action must not issue a second commit");
  assert.equal(second.status, "pending");

  release();
  const done = await first;
  assert.equal(done.status, "confirmed");
  assert.equal(attributor.actionStatus("save"), "confirmed");
});

test("report carries the schema version for the Go service bucket", () => {
  const { attributor } = makeAttributor();
  assert.equal(attributor.buildReport().schemaVersion, "v1");
});
