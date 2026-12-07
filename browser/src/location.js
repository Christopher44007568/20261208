import { locationHash } from './schema.js';

// Parse one V8/JavaScriptCore/Firefox-style stack frame.
// Returns null for frames that do not describe a source location.
export function parseStackFrame(line) {
  const trimmed = line.trim();
  const match = trimmed.match(
    /at\s+(?:(.+?)\s+\()?(?:(.+?):(\d+):(\d+))\)?\s*$/,
  );
  if (!match) {
    return null;
  }
  const [, fnName, file, lineNo, column] = match;
  return {
    function: fnName ?? null,
    file,
    line: Number(lineNo),
    column: Number(column),
  };
}

export function captureStack(skipFrames = 1) {
  const stack = new Error().stack ?? '';
  const lines = stack.split('\n').slice(1); // drop the "Error" header
  const frames = [];
  for (const line of lines) {
    const frame = parseStackFrame(line);
    if (frame) {
      frames.push(frame);
    }
  }
  return frames.slice(Math.max(0, skipFrames));
}

// Find the first frame that is not inside this package. Instrumentation lives
// in this module's directory, so the first external frame is the call site of
// addEventListener/removeEventListener in the application under audit.
export function captureCallerLocation(skipFrames = 0) {
  const frames = captureStack(2 + skipFrames);
  const here = new URL('.', import.meta.url).pathname;
  const caller = frames.find((frame) => !frame.file.includes(here)) ?? frames[0];
  if (!caller) {
    // Honest empty location: downstream code must not invent a fake site.
    return {
      file: null,
      line: null,
      column: null,
      function: null,
      hash: locationHash({}),
      stack: [],
    };
  }
  return { ...caller, hash: locationHash(caller), stack: frames };
}
