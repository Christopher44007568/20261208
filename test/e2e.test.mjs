import { spawn } from "node:child_process";
import net from "node:net";
import { after, before, describe, it } from "node:test";
import assert from "node:assert/strict";
import { setTimeout as sleep } from "node:timers/promises";

let server;
let BASE;

function freePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.listen(0, "127.0.0.1", () => {
      const port = srv.address().port;
      srv.close(() => resolve(port));
    });
    srv.on("error", reject);
  });
}

before(async () => {
  const bin = "/tmp/headermap-e2e";
  const PORT = await freePort();
  BASE = `http://127.0.0.1:${PORT}`;
  await new Promise((resolve, reject) => {
    const build = spawn("go", ["build", "-o", bin, "./cmd/server"], {
      cwd: new URL("..", import.meta.url).pathname,
      stdio: ["ignore", "pipe", "pipe"],
    });
    build.on("exit", (code) => (code === 0 ? resolve() : reject(new Error("go build failed"))));
  });
  server = spawn(bin, [], {
    cwd: new URL("..", import.meta.url).pathname,
    env: { ...process.env, ADDR: `:${PORT}` },
    stdio: ["ignore", "pipe", "pipe"],
  });
  server.stderr.on("data", () => {});
  for (let i = 0; i < 100; i++) {
    try {
      const res = await fetch(`${BASE}/api/state`);
      if (res.ok) return;
    } catch {
      // server still starting
    }
    await sleep(100);
  }
  throw new Error("test server did not start");
});

after(() => {
  server.kill("SIGTERM");
});

async function call(method, path, body, source = "toolbar", entryId = "e2e-1") {
  const res = await fetch(`${BASE}${path}`, {
    method,
    headers: {
      "Content-Type": "application/json",
      "X-Entry-Source": source,
      "X-Entry-Id": entryId,
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json();
  return { status: res.status, data };
}

const cleanBindings = [
  { leafId: "l_name", targetId: "t_customer_name" },
  { leafId: "l_age", targetId: "t_customer_age" },
  { leafId: "l_vip", targetId: "t_is_vip" },
  { leafId: "l_orderno", targetId: "t_order_no" },
  { leafId: "l_amount", targetId: "t_amount" },
  { leafId: "l_payday", targetId: "t_pay_date" },
];

describe("层级表头映射冲突台 e2e", () => {
  it("初始状态无冲突且静态页面可访问", async () => {
    const { data } = await call("GET", "/api/state");
    assert.equal(data.report.canApply, true);
    assert.equal(data.leaves.length, 6);
    const page = await fetch(`${BASE}/`);
    assert.equal(page.status, 200);
    assert.match(await page.text(), /层级表头映射冲突台/);
  });

  it("预览分别报告重复目标、缺失字段、类型冲突，并列出受影响字段", async () => {
    const bindings = [
      { leafId: "l_name", targetId: "t_customer_name" },
      { leafId: "l_orderno", targetId: "t_customer_name" }, // 重复目标
      { leafId: "l_age", targetId: "t_is_vip" },             // number->bool 类型冲突
      { leafId: "l_vip", targetId: "" },                     // 未映射（可选）
      { leafId: "l_amount", targetId: "t_amount" },
      { leafId: "l_payday", targetId: "t_pay_date" },
    ];
    const { status, data } = await call("POST", "/api/mappings/preview", { bindings }, "modal-dialog", "e2e-2");
    assert.equal(status, 200);
    assert.equal(data.canApply, false);
    assert.equal(data.summary.duplicateTargets, 1);
    assert.equal(data.summary.missingFields, 1); // 必填 t_order_no 缺失
    assert.equal(data.summary.typeConflicts, 1);
    const kinds = new Set(data.conflicts.map((c) => c.kind));
    assert.deepEqual([...kinds].sort(), ["duplicate_target", "missing_field", "type_conflict"]);
    assert.ok(data.affectedFields.length >= 6, "批量应用前必须列出受影响字段");
  });

  it("存在冲突时批量应用被 409 阻止并返回原因，且不写入历史", async () => {
    const bindings = cleanBindings.map((b) =>
      b.leafId === "l_amount" ? { ...b, targetId: "" } : b
    );
    const before = (await call("GET", "/api/history")).data.entries.length;
    const { status, data } = await call("POST", "/api/mappings/apply", { bindings }, "modal-dialog", "e2e-3");
    assert.equal(status, 409);
    assert.match(data.reason, /冲突/);
    assert.ok(data.report, "409 响应仍携带报告用于渲染受影响字段");
    const after = (await call("GET", "/api/history")).data.entries.length;
    assert.equal(before, after, "被阻止的应用不能产生历史");
  });

  it("拖动表头分组后按字段身份保持映射，位置变化不改绑", async () => {
    const reversed = ["l_payday", "l_amount", "l_orderno", "l_vip", "l_age", "l_name"];
    const { status, data } = await call("POST", "/api/headers/reorder", { orderedLeafIds: reversed }, "side-panel", "e2e-4");
    assert.equal(status, 200);
    assert.deepEqual(data.leaves.map((l) => l.id), reversed);
    const binding = data.bindings.find((b) => b.leafId === "l_name");
    assert.equal(binding.targetId, "t_customer_name", "已确认映射不因拖拽改绑");
  });

  it("干净映射可批量应用，随后撤销恢复原表头和映射", async () => {
    const applied = await call("POST", "/api/mappings/apply", { bindings: cleanBindings }, "toolbar", "e2e-5");
    assert.equal(applied.status, 200);
    const undo = await call("POST", "/api/mappings/undo", null, "toolbar", "e2e-5");
    assert.equal(undo.status, 200);
    // 撤销恢复到上一快照：当时表头是拖拽后的逆序
    assert.deepEqual(undo.data.leaves.map((l) => l.id), ["l_payday", "l_amount", "l_orderno", "l_vip", "l_age", "l_name"]);
    const hist = undo.data.history;
    assert.equal(hist.at(-1).undoable, false, "历史保留但标记为已撤销");
  });

  it("历史只读：GET 标记 readOnly，变更动词被拒绝", async () => {
    const hist = await call("GET", "/api/history");
    assert.equal(hist.data.readOnly, true);
    const post = await fetch(`${BASE}/api/history`, { method: "POST", body: "{}" });
    assert.notEqual(post.status, 200);
  });

  it("不同入口并行时历史只读、操作继续，接口桩记录来源与异常原因", async () => {
    const [a, b, c] = await Promise.all([
      call("GET", "/api/history", null, "toolbar", "parallel-1"),
      call("GET", "/api/state", null, "side-panel", "parallel-2"),
      call("POST", "/api/mappings/preview", { bindings: cleanBindings }, "modal-dialog", "parallel-3"),
    ]);
    assert.equal(a.status, 200);
    assert.equal(b.status, 200);
    assert.equal(c.data.canApply, true);

    const bad = cleanBindings.map((x) =>
      x.leafId === "l_age" ? { ...x, targetId: "t_is_vip" } : x
    ).map((x) => (x.leafId === "l_vip" ? { ...x, targetId: "" } : x));
    const blocked = await call("POST", "/api/mappings/apply", { bindings: bad }, "modal-dialog", "parallel-4");
    assert.equal(blocked.status, 409);

    const reqs = (await call("GET", "/api/requests")).data.requests;
    const sources = new Set(reqs.map((r) => r.source));
    for (const src of ["toolbar", "side-panel", "modal-dialog"]) {
      assert.ok(sources.has(src), `桩记录缺少来源 ${src}`);
    }
    const errored = reqs.filter((r) => r.hasError);
    assert.ok(errored.length > 0, "异常请求必须被记录");
    assert.ok(errored.every((r) => r.reason && r.reason.length > 0), "异常必须带原因");
  });

  it("非法 JSON 与未知字段身份返回 400 和中文原因", async () => {
    const res = await fetch(`${BASE}/api/mappings/preview`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Entry-Source": "toolbar" },
      body: "{broken",
    });
    assert.equal(res.status, 400);
    assert.match((await res.json()).reason, /JSON/);

    const unknown = await call("POST", "/api/mappings/preview", {
      bindings: [{ leafId: "ghost", targetId: "t_amount" }],
    }, "toolbar", "e2e-7");
    assert.equal(unknown.status, 400);
    assert.match(unknown.data.reason, /身份/);
  });
});
