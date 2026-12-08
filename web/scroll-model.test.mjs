import assert from "node:assert/strict";
import test from "node:test";
import {
  SCROLL_MODEL,
  clamp,
  maxScroll,
  modeSummary,
  nativeScrollLeft,
  normalizeScrollLeft,
  progress,
} from "./scroll-model.js";

test("LTR normal model is the identity mapping", () => {
  assert.equal(normalizeScrollLeft(180, SCROLL_MODEL.NORMAL, 500), 180);
  assert.equal(nativeScrollLeft(180, SCROLL_MODEL.NORMAL, 500), 180);
});

test("RTL negative model maps logical progress to negative native values", () => {
  assert.equal(normalizeScrollLeft(-180, SCROLL_MODEL.NEGATIVE, 500), 180);
  assert.equal(nativeScrollLeft(180, SCROLL_MODEL.NEGATIVE, 500), -180);
});

test("RTL reverse model starts at native maximum", () => {
  assert.equal(normalizeScrollLeft(500, SCROLL_MODEL.REVERSE, 500), 0);
  assert.equal(normalizeScrollLeft(320, SCROLL_MODEL.REVERSE, 500), 180);
  assert.equal(nativeScrollLeft(180, SCROLL_MODEL.REVERSE, 500), 320);
});

test("scroll math clamps to the available extent", () => {
  assert.equal(maxScroll({ scrollWidth: 720, clientWidth: 480 }), 240);
  assert.equal(maxScroll({ scrollWidth: 480, clientWidth: 720 }), 0);
  assert.equal(clamp(42, 0, 240), 42);
  assert.equal(clamp(300, 0, 240), 240);
  assert.equal(progress(120, 240), 0.5);
  assert.equal(progress(-20, 240), 0);
});

test("mode summaries describe the visible scrollbar side", () => {
  assert.equal(modeSummary("ltr", SCROLL_MODEL.NORMAL).side, "left");
  assert.equal(modeSummary("rtl", SCROLL_MODEL.NEGATIVE).side, "right");
  assert.equal(modeSummary("rtl", SCROLL_MODEL.REVERSE).side, "right");
});
