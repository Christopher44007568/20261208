import { test } from "node:test";
import assert from "node:assert/strict";

import {
  createUndoStack,
  importChunks,
  requestPaste,
  replaceWithPlaceholder,
} from "./paste-core.js";

test("cancelled import leaves value and undo stack untouched", () => {
  const stack = createUndoStack("original");
  stack.push("typed change");
  const depthBefore = stack.depth;

  const transaction = stack.begin("partial import");
  // simulate a partial application that the user then cancels
  transaction.rollback();

  assert.equal(stack.value, "typed change");
  assert.equal(stack.depth, depthBefore);
  assert.equal(stack.canUndo(), true);
  assert.equal(stack.canRedo(), false);

  // the pre-import undo entry still restores the truly original content
  assert.equal(stack.undo(), "original");
});

test("committed import records exactly one undo transaction", () => {
  const stack = createUndoStack("a");
  stack.push("b");
  const before = stack.depth;

  const transaction = stack.begin("c");
  transaction.commit();

  assert.equal(stack.depth, before + 1);
  assert.equal(stack.value, "c");
  assert.equal(stack.undo(), "b");
});

test("chunk import yields progress and can be cancelled mid-stream", async () => {
  const chunks = [
    { index: 0, html: "<p>1</p>", bytes: 6 },
    { index: 1, html: "<p>2</p>", bytes: 6 },
    { index: 2, html: "<p>3</p>", bytes: 6 },
    { index: 3, html: "<p>4</p>", bytes: 6 },
  ];
  const applied = [];
  let cancelled = false;

  const job = importChunks(chunks, {
    delayMs: 1,
    onChunk: (chunk) => {
      applied.push(chunk.index);
      if (chunk.index === 1) job.cancel();
    },
    onCancel: () => {
      cancelled = true;
    },
  });
  const finished = await job.promise;

  assert.equal(finished, false);
  assert.equal(cancelled, true);
  assert.deepEqual(applied, [0, 1]);
});

test("full chunk import reports completion", async () => {
  const chunks = Array.from({ length: 5 }, (_, i) => ({
    index: i,
    html: `<p>${i}</p>`,
    bytes: 6,
  }));
  let progressCalls = 0;
  let completed = false;

  const job = importChunks(chunks, {
    delayMs: 0,
    onProgress: () => progressCalls++,
    onComplete: () => {
      completed = true;
    },
  });
  const finished = await job.promise;

  assert.equal(finished, true);
  assert.equal(completed, true);
  assert.equal(progressCalls, 5);
});

test("requestPaste rejects when header and body versions disagree", async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () =>
    new Response(JSON.stringify({ bridgeVersion: "9.9.9", chunks: [] }), {
      status: 200,
      headers: { "X-Office-Paste-Bridge-Version": "1.0.0" },
    });
  try {
    await assert.rejects(() => requestPaste("/api/paste", "<p></p>"), /version mismatch/);
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("requestPaste returns payload when versions agree", async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () =>
    new Response(JSON.stringify({ bridgeVersion: "1.0.0", chunks: [] }), {
      status: 200,
      headers: { "X-Office-Paste-Bridge-Version": "1.0.0" },
    });
  try {
    const { payload, headerVersion } = await requestPaste("/api/paste", "<p></p>");
    assert.equal(payload.bridgeVersion, "1.0.0");
    assert.equal(headerVersion, "1.0.0");
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("failed image placeholder keeps the original source", () => {
  const source = "https://cdn.example/missing.png";
  const calls = [];
  const fakeImg = {
    ownerDocument: {
      createElement: (tag) => ({
        tagName: tag,
        attrs: {},
        textContent: "",
        className: "",
        setAttribute(name, value) {
          this.attrs[name] = value;
        },
      }),
    },
    getAttribute: (name) => (name === "data-paste-src" ? source : null),
    replaceWith(node) {
      calls.push(node);
    },
  };
  replaceWithPlaceholder(fakeImg, source);
  assert.equal(calls[0].className, "paste-image-placeholder");
  assert.equal(calls[0].attrs["data-paste-src"], source);
  assert.match(calls[0].textContent, /missing\.png/);
});
