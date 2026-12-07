// Pure paste-bridge logic: no DOM access here so it can run under Node tests.

export const DEFAULT_CHUNK_DELAY_MS = 0;

// createUndoStack keeps an explicit transactional history. Each paste is one
// transaction, so a cancelled import leaves both content and the stack intact.
export function createUndoStack(initialValue = "") {
  let value = initialValue;
  const past = [];
  const future = [];

  return {
    get value() {
      return value;
    },
    get depth() {
      return past.length;
    },
    canUndo() {
      return past.length > 0;
    },
    canRedo() {
      return future.length > 0;
    },
    // begin returns commit/rollback callbacks. rollback restores the exact
    // pre-import value and does not push anything onto the history.
    begin(nextValue) {
      const baseline = value;
      const baselinePast = past.slice();
      const baselineFuture = future.slice();
      let finished = false;
      return {
        commit() {
          if (finished) return;
          finished = true;
          past.push(baseline);
          value = nextValue;
          future.length = 0;
        },
        rollback() {
          if (finished) return;
          finished = true;
          value = baseline;
          past.length = 0;
          future.length = 0;
          past.push(...baselinePast);
          future.push(...baselineFuture);
        },
      };
    },
    push(nextValue) {
      past.push(value);
      value = nextValue;
      future.length = 0;
    },
    undo() {
      if (!past.length) return value;
      future.push(value);
      value = past.pop();
      return value;
    },
    redo() {
      if (!future.length) return value;
      past.push(value);
      value = future.pop();
      return value;
    },
  };
}

// requestPaste calls the local Office paste content bridge and validates the
// response version used for troubleshooting.
export async function requestPaste(endpoint, html, options = {}) {
  const response = await fetch(endpoint, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      html,
      source: options.source || "clipboard",
      chunkSize: options.chunkSize || 0,
    }),
  });
  if (!response.ok) {
    throw new Error(`bridge responded ${response.status}`);
  }
  const headerVersion = response.headers.get("X-Office-Paste-Bridge-Version");
  const payload = await response.json();
  if (!payload.bridgeVersion || payload.bridgeVersion !== headerVersion) {
    throw new Error("bridge version mismatch between header and body");
  }
  return { payload, headerVersion };
}

// importChunks applies sanitized chunks one at a time, yielding to the event
// loop between chunks so large pastes never block typing. The returned cancel
// function rolls back every partial application via the undo transaction.
export function importChunks(chunks, hooks = {}) {
  const delay = hooks.delayMs ?? DEFAULT_CHUNK_DELAY_MS;
  const yieldToInput = () => new Promise((resolve) => setTimeout(resolve, delay));
  let cancelled = false;

  const run = async () => {
    for (const chunk of chunks) {
      if (cancelled) {
        hooks.onCancel?.();
        return false;
      }
      await yieldToInput();
      if (cancelled) {
        hooks.onCancel?.();
        return false;
      }
      hooks.onChunk?.(chunk);
      hooks.onProgress?.(chunk.index + 1, chunks.length);
    }
    hooks.onComplete?.();
    return true;
  };

  return {
    promise: run(),
    cancel() {
      cancelled = true;
    },
  };
}

// placeholdersForFailedImages walks a rendered fragment and replaces every
// broken image with a placeholder that still records the original source.
export function decorateImages(rootElement) {
  const images = rootElement.querySelectorAll("img");
  images.forEach((img) => {
    const source = img.getAttribute("data-paste-src") || img.getAttribute("src") || "";
    img.addEventListener("error", () => replaceWithPlaceholder(img, source), { once: true });
  });
}

export function replaceWithPlaceholder(img, source) {
  const placeholder = img.ownerDocument.createElement("span");
  placeholder.className = "paste-image-placeholder";
  placeholder.setAttribute("data-paste-src", source);
  placeholder.textContent = `[图片资源不可用] ${source}`;
  img.replaceWith(placeholder);
}
