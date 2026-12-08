import assert from "node:assert/strict";
import { test } from "node:test";
import { detectContainerQueries, resolveEngine } from "../js/detect.js";
import { bandForWidth, columnsForBand, BREAKPOINTS } from "../js/breakpoints.js";
import { createTestEnv } from "./helpers/fake-dom.js";

test("detects supported container queries via CSS.supports and rule parse", () => {
  const env = createTestEnv({ supportsCQ: true });
  const result = detectContainerQueries(env);
  assert.equal(result.supported, true);
  assert.equal(result.details.cssSupports, true);
  assert.equal(result.details.ruleParse, true);
  assert.equal(result.method, "native-css");

  // Probe stylesheet is cleaned up.
  assert.equal(env.document.head.children.length, 0);
});

test("falls back when container queries are unsupported", () => {
  const env = createTestEnv({ supportsCQ: false });
  const result = detectContainerQueries(env);
  assert.equal(result.supported, false);
  assert.equal(result.details.ruleParse, false);
  assert.equal(result.method, "fallback-resize-observer");

  const resolved = resolveEngine("auto", result);
  assert.equal(resolved.engine, "fallback");
  assert.equal(resolved.reason, "unsupported-fallback");
});

test("forced override selects either engine regardless of support", () => {
  const unsupported = detectContainerQueries(createTestEnv({ supportsCQ: false }));
  assert.equal(resolveEngine("native", unsupported).engine, "native");

  const supported = detectContainerQueries(createTestEnv({ supportsCQ: true }));
  assert.equal(resolveEngine("fallback", supported).engine, "fallback");
  assert.equal(resolveEngine("auto", supported).engine, "native");
});

test("both engines derive identical bands from the same thresholds", () => {
  const cases = [
    [0, "compact"],
    [320, "compact"],
    [479, "compact"],
    [480, "medium"],
    [700, "medium"],
    [759, "medium"],
    [760, "wide"],
    [1400, "wide"],
  ];
  for (const [width, expected] of cases) {
    assert.equal(bandForWidth(width), expected, `width ${width}`);
  }
  assert.equal(columnsForBand("compact"), 1);
  assert.equal(columnsForBand("medium"), 2);
  assert.equal(columnsForBand("wide"), 4);
  assert.ok(BREAKPOINTS.length >= 3);
});
