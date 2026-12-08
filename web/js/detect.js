// Feature detection for CSS container queries.
//
// Detection is deliberately layered:
//   1. CSS.supports("container-type", "inline-size") covers the static
//      property surface.
//   2. A real @container rule is inserted into a temporary stylesheet and
//      read back, because some environments expose the property but cannot
//      parse the at-rule.
// A forced override ("native" | "fallback") lets the lab exercise either
// implementation regardless of the real browser capability.

export function detectContainerQueries(env = globalThis) {
  const result = {
    supported: false,
	method: "none",
	details: {
	  cssSupports: false,
	  ruleParse: false,
	  hasResizeObserver: false,
	},
  };

  const doc = env.document;
  const CSS = env.CSS;

  if (CSS && typeof CSS.supports === "function") {
    try {
      result.details.cssSupports =
        CSS.supports("container-type", "inline-size") &&
        CSS.supports("container", "inline-size");
    } catch {
      result.details.cssSupports = false;
    }
  }

  if (doc && typeof doc.createElement === "function" && result.details.cssSupports) {
    result.details.ruleParse = probeAtRule(doc);
  }

  result.details.hasResizeObserver = typeof env.ResizeObserver === "function";
  result.supported = result.details.cssSupports && result.details.ruleParse;
  result.method = result.supported ? "native-css" : "fallback-resize-observer";
  return result;
}

function probeAtRule(doc) {
  const style = doc.createElement("style");
  style.setAttribute("data-cq-probe", "");
  doc.head.appendChild(style);
  const sheet = style.sheet;
  let parsed = false;
  try {
    if (sheet && typeof sheet.insertRule === "function") {
      const idx = sheet.insertRule(
        "@container (min-width: 1px) { [data-cq-probe-target] { --cq-ok: 1; } }",
        sheet.cssRules.length,
      );
      const rule = sheet.cssRules[idx];
      parsed =
        !!rule &&
        (rule.type === 4 /* CSSRule.CONTAINER_RULE */ ||
          /@container/i.test(rule.cssText || ""));
    }
  } catch {
    parsed = false;
  } finally {
    style.remove();
  }
  return parsed;
}

// resolveEngine picks the implementation, honoring a forced lab override.
export function resolveEngine(forced, detection) {
  if (forced === "native" || forced === "fallback") {
    return {
      engine: forced,
      reason: `forced:${forced}`,
      nativeAvailable: detection.supported,
    };
  }
  return {
    engine: detection.supported ? "native" : "fallback",
    reason: detection.supported ? "feature-detected" : "unsupported-fallback",
    nativeAvailable: detection.supported,
  };
}
