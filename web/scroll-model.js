export const SCROLL_MODEL = {
  NORMAL: "normal",
  NEGATIVE: "negative",
  REVERSE: "reverse",
};

export const clamp = (value, min, max) => Math.max(min, Math.min(max, value));

export const maxScroll = ({ scrollWidth, clientWidth }) =>
  Math.max(0, scrollWidth - clientWidth);

export const progress = (logical, max) => {
  if (!Number.isFinite(max) || max <= 0) return 0;
  return clamp(logical / max, 0, 1);
};

export const normalizeScrollLeft = (native, model, max) => {
  if (model === SCROLL_MODEL.NEGATIVE) return -native;
  if (model === SCROLL_MODEL.REVERSE) return max - native;
  return native;
};

export const nativeScrollLeft = (logical, model, max) => {
  if (model === SCROLL_MODEL.NEGATIVE) return -logical;
  if (model === SCROLL_MODEL.REVERSE) return max - logical;
  return logical;
};

export const directionForDelta = (delta) =>
  delta >= 0 ? "forward" : "backward";

export const modeSummary = (containerMode, model) => {
  if (containerMode !== "rtl") {
    return {
      label: "正向轴",
      detail: "scrollLeft 0 → +max",
      side: "left",
      model: SCROLL_MODEL.NORMAL,
    };
  }
  if (model === SCROLL_MODEL.REVERSE) {
    return {
      label: "反向轴",
      detail: "scrollLeft max → 0",
      side: "right",
      model: SCROLL_MODEL.REVERSE,
    };
  }
  return {
    label: "负向轴",
    detail: "scrollLeft 0 → −max",
    side: "right",
    model: SCROLL_MODEL.NEGATIVE,
  };
};

export const formatSigned = (value, digits = 0) => {
  const rounded = Number(value).toFixed(digits);
  return value >= 0 ? `+${rounded}` : rounded;
};

export const formatPx = (value, digits = 0) => {
  const rounded = Number(value).toFixed(digits);
  return `${rounded} px`;
};

export function detectScrollModel(element, containerMode) {
  if (containerMode !== "rtl") return SCROLL_MODEL.NORMAL;
  const original = element.scrollLeft;
  element.scrollLeft = -1;
  const acceptedNegative = element.scrollLeft;
  element.scrollLeft = original;
  if (acceptedNegative === -1) return SCROLL_MODEL.NEGATIVE;
  return SCROLL_MODEL.REVERSE;
}
