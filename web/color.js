// Pure color helpers shared by the browser UI and Node unit tests.
// No DOM access in this module.

export function isBlankColor(value) {
  if (value === null || value === undefined) return true;
  return String(value).trim() === "";
}

export function hexToRgb(hex) {
  let value = String(hex).trim();
  if (!value.startsWith("#")) return null;
  value = value.slice(1);
  if (value.length === 3) {
    value = value.split("").map((c) => c + c).join("");
  }
  if (!/^[0-9a-fA-F]{6}$/.test(value)) return null;
  const int = parseInt(value, 16);
  return { r: (int >> 16) & 255, g: (int >> 8) & 255, b: int & 255, a: 1 };
}

export function parseColor(input) {
  if (input === null || input === undefined) return null;
  const raw = String(input).trim();
  if (raw === "") return null;
  if (raw.startsWith("#")) return hexToRgb(raw);

  const rgba = raw.match(/^rgba?\(\s*([^)]+)\)$/i);
  if (!rgba) return null;
  const parts = rgba[1].split(",").map((p) => p.trim());
  if (parts.length < 3 || parts.length > 4) return null;
  const nums = parts.map(Number);
  if (nums.slice(0, 3).some((n) => Number.isNaN(n) || n < 0 || n > 255)) return null;
  let alpha = 1;
  if (parts.length === 4) {
    alpha = nums[3];
    if (Number.isNaN(alpha) || alpha < 0 || alpha > 1) return null;
  }
  return { r: nums[0], g: nums[1], b: nums[2], a: alpha };
}

// Alpha-composite foreground over a backdrop (both sRGB, normalized 0..255).
export function compositeOver(foreground, backdrop) {
  const fg = parseColor(foreground);
  const bg = parseColor(backdrop) || { r: 255, g: 255, b: 255, a: 1 };
  if (!fg) return null;
  const a = fg.a;
  return {
    r: Math.round(fg.r * a + bg.r * (1 - a)),
    g: Math.round(fg.g * a + bg.g * (1 - a)),
    b: Math.round(fg.b * a + bg.b * (1 - a)),
    a: 1,
  };
}

function channelLuminance(channel) {
  const srgb = channel / 255;
  return srgb <= 0.03928 ? srgb / 12.92 : Math.pow((srgb + 0.055) / 1.055, 2.4);
}

export function relativeLuminance(color) {
  const parsed = typeof color === "string" ? parseColor(color) : color;
  if (!parsed) return null;
  const r = channelLuminance(parsed.r);
  const g = channelLuminance(parsed.g);
  const b = channelLuminance(parsed.b);
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

// WCAG 2.x contrast ratio. Translucent colors are composited on white first.
export function contrastRatio(colorA, colorB) {
  const prepare = (color) => {
    const parsed = parseColor(color);
    if (!parsed) return null;
    return parsed.a < 1 ? compositeOver(color, "#ffffff") : parsed;
  };
  const a = relativeLuminance(prepare(colorA));
  const b = relativeLuminance(prepare(colorB));
  if (a === null || b === null) return null;
  const lighter = Math.max(a, b);
  const darker = Math.min(a, b);
  return (lighter + 0.05) / (darker + 0.05);
}

export const CONTRAST_THRESHOLDS = {
  text: 4.5,
  overlay: 4.5,
  focus: 3,
};

// Validates one operation. Focus and overlay checks are kept separate so the
// UI can report them independently.
export function validateOperation(op) {
  const threshold = CONTRAST_THRESHOLDS[op.role] || CONTRAST_THRESHOLDS.text;
  if (isBlankColor(op.foreground) || isBlankColor(op.surface)) {
    return {
      pass: false,
      ratio: null,
      threshold,
      role: op.role,
      error: "blank-color",
      note: "空白颜色视为错误，未参与对比度计算",
    };
  }
  const ratio = contrastRatio(op.foreground, op.surface);
  if (ratio === null) {
    return {
      pass: false,
      ratio: null,
      threshold,
      role: op.role,
      error: "unparseable-color",
      note: "颜色无法解析",
    };
  }
  return {
    pass: ratio >= threshold,
    ratio: Number(ratio.toFixed(2)),
    threshold,
    role: op.role,
    note:
      op.role === "focus"
        ? "焦点轮廓按非文本 3:1 独立校验"
        : op.role === "overlay"
          ? "透明叠加先合成再按 4.5:1 校验"
          : "正文文本按 4.5:1 校验",
  };
}

// Guards against stale in-flight responses. A response is accepted only when
// the request token matches the current one and the user is still on the
// color-function stage.
export function classifyResponse({ requestToken, currentToken, requestStage, currentStage }) {
  if (requestToken !== currentToken) {
    return { accepted: false, reason: "superseded" };
  }
  if (requestStage !== "color" || currentStage !== "color") {
    return { accepted: false, reason: "stage-left" };
  }
  return { accepted: true, reason: null };
}

