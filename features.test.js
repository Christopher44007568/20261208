import test from "node:test";
import assert from "node:assert/strict";
import { evaluateFunction, resolveColors } from "./web/features.js";
import { validateOperation, compositeOver, contrastRatio } from "./web/color.js";

const modernBrowser = { colorMix: true, relative: true };
const legacyBrowser = { colorMix: false, relative: false };
const base = process.env.PREVIEW_BASE || "http://localhost:8100";

test("color-mix is evaluated when supported, otherwise static fallback wins", () => {
  const op = {
    kind: "color-mix",
    function: "color-mix(in oklab, #2563eb 72%, white)",
    fallback: "#3b74d6",
  };
  const modern = evaluateFunction(op, modernBrowser);
  assert.equal(modern.reason, "function");
  assert.match(modern.value, /^rgba\(/);

  const legacy = resolveColors(op, legacyBrowser);
  assert.equal(legacy.source, "fallback");
  assert.equal(legacy.effective, "#3b74d6");
  assert.equal(legacy.hardError, false);
});

test("relative color alpha is parsed and preserved", () => {
  const result = evaluateFunction(
    { kind: "relative", function: "rgb(from #1f2937 r g b / 0.86)", fallback: "#3c4654" },
    modernBrowser,
  );
  assert.equal(result.value, "rgba(31, 41, 55, 0.86)");
});

test("unparseable syntax never yields a blank color; fallback is used", () => {
  const op = {
    kind: "relative",
    function: "rgb(from not-a-color r g b)",
    fallback: "#b91c1c",
  };
  const resolved = resolveColors(op, modernBrowser);
  assert.equal(resolved.source, "fallback");
  assert.ok(resolved.effective);
});

test("blank fallback with unsupported function is a hard error, not a blank swatch", () => {
  const resolved = resolveColors(
    { kind: "color-mix", function: "color-mix(in oklab, #7c3aed 70%, white)", fallback: "   " },
    legacyBrowser,
  );
  assert.equal(resolved.hardError, true);
  assert.equal(resolved.effective, null);

  const validation = validateOperation({
    role: "text",
    foreground: "#ffffff",
    surface: " ",
  });
  assert.equal(validation.pass, false);
  assert.equal(validation.error, "blank-color");
});

test("full default-scenario pipeline passes every role on a modern browser", async () => {
  const res = await fetch(`${base}/api/color-operations?scenario=default`);
  const data = await res.json();
  assert.equal(data.count, 6);
  for (const op of data.results) {
    const resolved = resolveColors(op, modernBrowser);
    assert.equal(resolved.hardError, false, `${op.id} must resolve to a real color`);
    let surface =
      op.surfaceIsPanel || op.role === "focus" ? "#eef2f7" : resolved.effective;
    let foreground = op.foreground;
    if (op.role === "overlay") {
      // Scrim composites over the underlying content before text contrast.
      const composited = compositeOver(resolved.effective, "#94a3b8");
      surface = `rgb(${composited.r}, ${composited.g}, ${composited.b})`;
      assert.ok(contrastRatio(foreground, surface) >= 4.5, `${op.id} overlay ratio`);
    }
    const check = validateOperation({
      role: op.role,
      foreground,
      surface,
    });
    assert.equal(check.pass, true, `${op.id} contrast ${check.ratio} vs ${check.threshold}`);
  }
});

test("stress scenario contains entries that lock the apply gate", async () => {
  const res = await fetch(`${base}/api/color-operations?scenario=stress`);
  const data = await res.json();
  const failures = data.results
    .map((op) => resolveColors(op, modernBrowser))
    .filter((r) => r.hardError);
  assert.ok(failures.length >= 1, "blank fallback must produce a hard error");
});
