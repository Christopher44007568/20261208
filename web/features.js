import { parseColor, isBlankColor } from "./color.js";

export function detectSupport() {
  const supportsCss = (declaration) => {
    try {
      return typeof CSS !== "undefined" && CSS.supports(declaration);
    } catch {
      return false;
    }
  };
  return {
    colorMix: supportsCss("color", "color-mix(in srgb, red 50%, blue)"),
    relative: supportsCss("color", "rgb(from red r g b)"),
  };
}

function parseColorMix(fn) {
  const named = { white: "#ffffff", black: "#000000" };
  const match = fn.match(
    /color-mix\(\s*in\s+\w+\s*,\s*(#[0-9a-fA-F]{3,6})\s+(\d+)%\s*,\s*(transparent|white|black|#[0-9a-fA-F]{3,6})\s*\)/,
  );
  if (!match) return null;
  const base = parseColor(match[1]);
  if (!base) return null;
  const percentage = Number(match[2]) / 100;
  const targetToken = named[match[3]] || match[3];
  if (targetToken === "transparent") {
    // Mixing with transparent preserves hue/channels; only alpha scales.
    return `rgba(${base.r}, ${base.g}, ${base.b}, ${percentage})`;
  }
  const target = parseColor(targetToken);
  if (!target) return null;
  const mix = (a, b) => Math.round(a * percentage + b * (1 - percentage));
  return `rgba(${mix(base.r, target.r)}, ${mix(base.g, target.g)}, ${mix(base.b, target.b)}, 1)`;
}

function parseRelative(fn) {
  const match = fn.match(/rgb\(from\s+(#[0-9a-fA-F]{3,6})\s+r\s+g\s+b(?:\s*\/\s*([\d.]+))?\)/);
  if (!match) return null;
  const base = parseColor(match[1]);
  if (!base) return null;
  const alpha = match[2] === undefined ? 1 : Number(match[2]);
  return `rgba(${base.r}, ${base.g}, ${base.b}, ${alpha})`;
}

// Conservative evaluator. Anything we cannot parse returns null so the caller
// must pick the static fallback instead of rendering an empty color.
export function evaluateFunction(op, support) {
  if (isBlankColor(op.function)) return { value: null, reason: "blank-function" };
  if (op.kind === "static") {
    return { value: op.function.trim(), reason: "static" };
  }
  if (op.kind === "color-mix" && !support.colorMix) {
    return { value: null, reason: "unsupported" };
  }
  if (op.kind === "relative" && !support.relative) {
    return { value: null, reason: "unsupported" };
  }
  const value = op.kind === "color-mix" ? parseColorMix(op.function) : parseRelative(op.function);
  if (value === null || isBlankColor(value)) {
    return { value: null, reason: "unparseable" };
  }
  return { value, reason: "function" };
}

// Builds the renderable color pair for one operation.
export function resolveColors(op, support) {
  const evaluated = evaluateFunction(op, support);
  const fallbackUsable = !isBlankColor(op.fallback) && parseColor(op.fallback) !== null;

  let effective;
  let source;
  if (evaluated.value) {
    effective = evaluated.value;
    source = "function";
  } else if (fallbackUsable) {
    effective = op.fallback.trim();
    source = "fallback";
  } else {
    effective = null;
    source = "none";
  }

  return {
    effective,
    source,
    functionReason: evaluated.reason,
    fallbackUsable,
    hardError: effective === null,
  };
}
