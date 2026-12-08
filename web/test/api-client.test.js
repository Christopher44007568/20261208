import assert from "node:assert/strict";
import { test } from "node:test";
import { ApiClient } from "../js/api-client.js";
import { StagingClient, makeTaskId } from "../js/staging-client.js";

function fakeEnv(handlers) {
  const calls = [];
  const fetchImpl = async (url, options = {}) => {
    calls.push({ url, options });
    const handler = handlers.find((h) => {
      if (!url.includes(h.match)) {
        return false;
      }
      if (h.match === "/api/staging") {
        // Collection endpoint only; item paths end with /api/staging/{id}.
        return url.replace(/\/$/, "") === "/api/staging";
      }
      return true;
    });
    if (!handler) {
      throw new Error(`unexpected fetch to ${url}`);
    }
    return handler.respond(options);
  };
  return {
    calls,
    fetch: fetchImpl,
    setTimeout: globalThis.setTimeout.bind(globalThis),
    clearTimeout: globalThis.clearTimeout.bind(globalThis),
    AbortController: globalThis.AbortController,
    performance: { now: (() => { let t = 0; return () => (t += 5); })() },
  };
}

function jsonResponse(status, body, headers = {}) {
  return {
    status,
    ok: status >= 200 && status < 300,
    headers: { get: (name) => headers[name] ?? null },
    json: async () => body,
  };
}

test("upstream call records response time for success and offline modes", async () => {
  const env = fakeEnv([
    { match: "/api/upstream/orders", respond: () => jsonResponse(200, { payload: "ok" }, { "X-Proxy-Mode": "success" }) },
  ]);
  const client = new ApiClient("", env);
  const ok = await client.callUpstream();
  assert.equal(ok.ok, true);
  assert.equal(ok.mode, "success");
  assert.ok(ok.responseTimeMs > 0);

  const offlineEnv = fakeEnv([
    { match: "/api/upstream/orders", respond: () => jsonResponse(503, { error: "upstream offline" }, { "X-Proxy-Mode": "offline" }) },
  ]);
  const offlineClient = new ApiClient("", offlineEnv);
  const failed = await offlineClient.callUpstream();
  assert.equal(failed.ok, false);
  assert.equal(failed.status, 503);
  assert.equal(failed.mode, "offline");
  assert.ok(failed.responseTimeMs > 0, "offline call must still preserve response time");
});

test("timeout responses are flagged and keep response time", async () => {
  const env = fakeEnv([
    { match: "/api/upstream/orders", respond: () => jsonResponse(504, { error: "upstream timeout" }, { "X-Proxy-Mode": "timeout" }) },
  ]);
  const client = new ApiClient("", env);
  const rec = await client.callUpstream();
  assert.equal(rec.timedOut, true);
  assert.equal(rec.status, 504);
  assert.ok(rec.responseTimeMs >= 0);
});

test("mode switch and metrics go through the proxy", async () => {
  const env = fakeEnv([
    { match: "/api/proxy/mode", respond: () => jsonResponse(200, { mode: "timeout" }) },
    { match: "/api/proxy/metrics", respond: () => jsonResponse(200, { total: 3 }) },
  ]);
  const client = new ApiClient("", env);
  const res = await client.setMode("timeout");
  assert.equal(res.body.mode, "timeout");
  const metrics = await client.metrics();
  assert.equal(metrics.total, 3);
});

test("staging flow: create, source deletion orphans, then resume with task id", async () => {
  const store = new Map();
  const env = fakeEnv([
    {
      match: "/resume",
      respond: () => {
        const id = env.calls.at(-1).url.split("/").slice(-2, -1)[0];
        const rec = store.get(id);
        rec.status = "resumed";
        return jsonResponse(200, rec);
      },
    },
    {
      match: "/deleted",
      respond: () => {
        for (const rec of store.values()) {
          rec.status = "orphaned";
        }
        return jsonResponse(200, { orphaned: store.size });
      },
    },
    {
      match: "/api/staging",
      respond: (options) => {
        const body = JSON.parse(options.body);
        const rec = { ...body, status: "draft", rev: 1 };
        store.set(rec.taskId, rec);
        return jsonResponse(201, rec);
      },
    },
    {
      match: "/api/staging/",
      respond: () => {
        const id = env.calls.at(-1).url.split("/").pop();
        return jsonResponse(200, store.get(id));
      },
    },
  ]);
  const client = new StagingClient("", env);

  const taskId = makeTaskId("src-7");
  assert.match(taskId, /^task-src-7-/);

  const created = await client.create({
    taskId,
    sourceId: "src-7",
    payload: { selected: ["row-2"], view: "cards" },
  });
  assert.equal(created.status, "draft");

  const marked = await client.markSourceDeleted("src-7");
  assert.equal(marked.orphaned, 1);

  const fetched = await client.get(taskId);
  assert.equal(fetched.status, "orphaned");
  assert.deepEqual(fetched.payload.selected, ["row-2"]);

  const resumed = await client.resume(taskId);
  assert.equal(resumed.status, "resumed");
  assert.deepEqual(resumed.payload, { selected: ["row-2"], view: "cards" });
});

test("staging client surfaces HTTP errors", async () => {
  const env = fakeEnv([
    { match: "/api/staging/missing", respond: () => jsonResponse(404, { error: "staging: record not found" }) },
  ]);
  const client = new StagingClient("", env);
  await assert.rejects(() => client.get("missing"), /record not found/);
});
