import { classifyResponse } from "./color.js";

// Central state. Only one color-operations request is valid at a time and its
// result is dropped if the user changed filters or left the color stage.
export function createStore() {
  const state = {
    stage: "filter", // filter | color | review
    requestToken: 0,
    requestStage: null,
    abortController: null,
    scenario: "default",
    role: "all",
    kind: "all",
    theme: "light",
    appliedTheme: "light",
    operations: [],
    ignored: 0,
    lastError: null,
  };

  const listeners = new Set();
  const notify = () => listeners.forEach((fn) => fn(state));

  return {
    state,
    subscribe(fn) {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    setStage(stage) {
      state.stage = stage;
      notify();
    },
    setFilters(patch) {
      Object.assign(state, patch);
      notify();
    },
    setTheme(theme) {
      state.theme = theme;
      notify();
    },
    commitTheme() {
      // Preview failures must never reach the formal theme.
      state.appliedTheme = state.theme;
      notify();
    },
    beginRequest(stage) {
      state.requestToken += 1;
      state.requestStage = stage;
      if (state.abortController) state.abortController.abort();
      state.abortController = new AbortController();
      return {
        token: state.requestToken,
        signal: state.abortController.signal,
      };
    },
    // Gate applied when resolving every in-flight response.
    acceptResponse(token) {
      const verdict = classifyResponse({
        requestToken: token,
        currentToken: state.requestToken,
        requestStage: state.requestStage,
        currentStage: state.stage,
      });
      if (!verdict.accepted) {
        state.ignored += 1;
        notify();
      }
      return verdict;
    },
    setOperations(operations) {
      state.operations = operations;
      state.lastError = null;
      notify();
    },
    setError(error) {
      state.lastError = error;
      notify();
    },
    get ignoredCount() {
      return state.ignored;
    },
  };
}
