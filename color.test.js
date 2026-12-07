import test from "node:test";
import assert from "node:assert/strict";
import {
  isBlankColor,
  parseColor,
  compositeOver,
  contrastRatio,
  validateOperation,
  classifyResponse,
} from "./web/color.js";

test("isBlankColor treats whitespace and nullish as blank", () => {
  assert.equal(isBlankColor(""), true);
  assert.equal(isBlankColor("   "), true);
  assert.equal(isBlankColor(null), true);
  assert.equal(isBlankColor(undefined), true);
  assert.equal(isBlankColor("#fff"), false);
});

test("parseColor supports hex, short hex and rgba", () => {
  assert.deepEqual(parseColor("#fff"), { r: 255, g: 255, b: 255, a: 1 });
  assert.deepEqual(parseColor("#1f2937"), { r: 31, g: 41, b: 55, a: 1 });
  assert.deepEqual(parseColor("rgba(15, 23, 42, 0.55)"), { r: 15, g: 23, b: 42, a: 0.55 });
  assert.equal(parseColor("not-a-color"), null);
  assert.equal(parseColor("rgb(from red r g b)"), null);
});

test("compositeOver alpha blends onto backdrop", () => {
  const blended = compositeOver("rgba(0, 0, 0, 0.5)", "#ffffff");
  assert.deepEqual(blended, { r: 128, g: 128, b: 128, a: 1 });
  const opaque = compositeOver("#000000", "#ffffff");
  assert.deepEqual(opaque, { r: 0, g: 0, b: 0, a: 1 });
});

test("contrastRatio matches known WCAG values", () => {
  assert.equal(contrastRatio("#ffffff", "#ffffff"), 1);
  const blackWhite = contrastRatio("#000000", "#ffffff");
  assert.ok(Math.abs(blackWhite - 21) < 0.01);
  const translucent = contrastRatio("rgba(0,0,0,0.5)", "#ffffff");
  assert.ok(Math.abs(translucent - 3.95) < 0.01);
});

test("validateOperation separates text, overlay and focus thresholds", () => {
  const text = validateOperation({
    role: "text",
    foreground: "#777777",
    surface: "#ffffff",
  });
  assert.equal(text.pass, false);
  assert.equal(text.threshold, 4.5);

  const focus = validateOperation({
    role: "focus",
    foreground: "#777777",
    surface: "#ffffff",
  });
  assert.equal(focus.pass, true);
  assert.equal(focus.threshold, 3);

  const overlay = validateOperation({
    role: "overlay",
    foreground: "#f8fafc",
    surface: "rgba(15, 23, 42, 0.65)",
  });
  assert.equal(overlay.pass, true);
});

test("blank colors are reported as errors without a ratio", () => {
  const result = validateOperation({ role: "text", foreground: "  ", surface: "#fff" });
  assert.equal(result.pass, false);
  assert.equal(result.error, "blank-color");
  assert.equal(result.ratio, null);
});

test("classifyResponse rejects superseded and stage-left responses", () => {
  assert.equal(
    classifyResponse({
      requestToken: "t1",
      currentToken: "t2",
      requestStage: "color",
      currentStage: "color",
    }).accepted,
    false,
  );
  assert.equal(
    classifyResponse({
      requestToken: "t1",
      currentToken: "t1",
      requestStage: "color",
      currentStage: "review",
    }).reason,
    "stage-left",
  );
  assert.equal(
    classifyResponse({
      requestToken: "t1",
      currentToken: "t1",
      requestStage: "color",
      currentStage: "color",
    }).accepted,
    true,
  );
});

