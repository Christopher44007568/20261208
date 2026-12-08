/*
 * Audit trail for capability detection.
 *
 * Hard rule: once a capability entry (its probe source object) has been
 * unloaded, any result that resolves afterwards must not touch matrix state
 * or the UI. Those late results are recorded here only, tagged
 * "late-after-unload", so nothing is silently dropped but nothing resurrects
 * a removed entry either.
 */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  } else {
    root.AuditLog = api;
  }
})(typeof self !== 'undefined' ? self : this, function () {
  'use strict';

  const MAX_ENTRIES = 200;

  function create(clock) {
    const now =
      clock ||
      function () {
        return new Date().toISOString();
      };
    const entries = [];
    const listeners = new Set();

    function record(event) {
      const entry = {
        at: now(),
        capability: event.capability || 'unknown',
        status: event.status || 'unknown',
        detail: event.detail || '',
        reason: event.reason || 'normal',
      };
      entries.push(entry);
      if (entries.length > MAX_ENTRIES) {
        entries.splice(0, entries.length - MAX_ENTRIES);
      }
      listeners.forEach(function (listener) {
        try {
          listener(entry);
        } catch (_err) {
          /* a broken view must not break detection */
        }
      });
      return entry;
    }

    function all() {
      return entries.slice();
    }

    function clear() {
      entries.length = 0;
      listeners.forEach(function (listener) {
        try {
          listener(null);
        } catch (_err) {
          /* ignore */
        }
      });
    }

    function subscribe(listener) {
      listeners.add(listener);
      return function unsubscribe() {
        listeners.delete(listener);
      };
    }

    return { record: record, all: all, clear: clear, subscribe: subscribe };
  }

  return { create: create, LATE_AFTER_UNLOAD: 'late-after-unload' };
});
