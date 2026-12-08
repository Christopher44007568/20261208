// Shared breakpoint vocabulary. Both the native container-query engine and
// the ResizeObserver fallback derive their state from these thresholds, so
// the two implementations always report the same width band.

export const BREAKPOINTS = [
  { name: "compact", maxWidth: 480 },
  { name: "medium", maxWidth: 760 },
  { name: "wide", maxWidth: Infinity },
];

export function bandForWidth(width) {
  for (const bp of BREAKPOINTS) {
    if (width < bp.maxWidth) {
      return bp.name;
    }
  }
  return BREAKPOINTS[BREAKPOINTS.length - 1].name;
}

export function columnsForBand(band) {
  switch (band) {
    case "compact":
      return 1;
    case "medium":
      return 2;
    default:
      return 4;
  }
}
