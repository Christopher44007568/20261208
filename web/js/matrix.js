/*
 * Capability matrix controller.
 *
 * Responsibilities and guarantees:
 *  - Each entry starts in "detecting" and resolves independently.
 *  - API-missing, permission-denied and insecure-context stay distinct.
 *  - A permission refusal is NEVER cached as "unsupported", and no negative
 *    result is persisted: every mount/page switch runs fresh probes.
 *  - Removing a capability source object unloads the entry; any result that
 *    arrives afterwards goes to the audit log only, never back into state.
 *  - Simulation overrides re-run only the targeted capability entry; other
 *    entries and the real source objects are untouched.
 */
(function (root, factory) {
  const api = factory(
    typeof root.Capabilities !== 'undefined' ? root.Capabilities : null,
    typeof root.AuditLog !== 'undefined' ? root.AuditLog : null,
  );
  if (typeof module === 'object' && module.exports) {
    module.exports = factory(require('./capabilities.js'), require('./audit.js'));
  } else {
    root.Matrix = api;
  }
})(typeof self !== 'undefined' ? self : this, function (Capabilities, AuditLog) {
  'use strict';

  const DETECTING = 'detecting';

  // Build a synthetic host environment. We compose fresh objects and never
  // mutate the real window/document/navigator/screen, so switching a
  // simulation cannot permanently damage real detection.
  function buildEnv(base, simulation) {
    const sim = simulation || {};
    const win = Object.create(base.window);
    const doc = Object.create(base.document);
    const nav = Object.create(base.navigator);
    const scr = Object.create(base.screen || {});

    win.isSecureContext = sim.secure === false ? false : base.window.isSecureContext !== false;

    function ctor(name, present) {
      if (present === false) {
        Object.defineProperty(win, name, { value: undefined, configurable: true, writable: true });
      }
    }
    ctor('IntersectionObserver', sim.observersPresent);
    ctor('MutationObserver', sim.observersPresent);
    ctor('ResizeObserver', sim.observersPresent);

    const elementFactory = function () {
      const el = base.document.createElement('div');
      if (sim.popover === false) {
        delete el.showPopover;
        delete el.hidePopover;
      }
      if (sim.fullscreen === false) {
        delete el.requestFullscreen;
        delete el.webkitRequestFullscreen;
        delete el.mozRequestFullScreen;
        delete el.msRequestFullscreen;
      }
      return el;
    };
    doc.createElement = elementFactory;
    if (sim.fullscreen === false) {
      delete doc.exitFullscreen;
    }

    if (sim.clipboard === false || sim.secure === false) {
      delete nav.clipboard;
    }
    if (sim.orientation === false) {
      delete scr.orientation;
      delete nav.msOrientation;
    }

    // A synthetic Permissions API that can deny a named permission without
    // the browser actually revoking anything. Unknown names stay "unknown".
    nav.permissions = {
      query: function (descriptor) {
        const denied = sim.deniedPermissions || [];
        if (denied.indexOf(descriptor.name) !== -1) {
          return Promise.resolve({ state: 'denied' });
        }
        const real = base.navigator && base.navigator.permissions;
        if (real && typeof real.query === 'function') {
          return real.query(descriptor).catch(function () {
            return { state: 'unknown' };
          });
        }
        return Promise.resolve({ state: 'unknown' });
      },
    };

    return { window: win, document: doc, navigator: nav, screen: scr };
  }

  function create(options) {
    const opts = options || {};
    const baseEnv = opts.env || Capabilities.defaultEnv();
    const audit = opts.audit || AuditLog.create(opts.clock);
    const state = {};
    const sims = {};
    const listeners = new Set();

    Capabilities.catalog().forEach(function (item) {
      state[item.id] = {
        id: item.id,
        label: item.label,
        fallback: item.fallback,
        phase: DETECTING,
        result: null,
        mounted: true,
        generation: 0,
      };
    });

    function snapshot() {
      return Capabilities.catalog().map(function (item) {
        const entry = state[item.id];
        return {
          id: entry.id,
          label: entry.label,
          fallback: entry.fallback,
          phase: entry.phase,
          mounted: entry.mounted,
          result: entry.result ? {
            status: entry.result.status,
            detail: entry.result.detail,
            fallback: entry.result.fallback,
          } : null,
        };
      });
    }

    function emit() {
      const view = snapshot();
      listeners.forEach(function (listener) {
        try {
          listener(view);
        } catch (_err) {
          /* keep detection independent of view failures */
        }
      });
    }

    // Probe one entry. The generation token is captured up-front; if the entry
    // is unloaded (source object removed) before the promise settles, the
    // outcome is audit-only and never written back to state.
    function probe(id) {
      const entry = state[id];
      entry.mounted = true;
      const generation = entry.generation;
      entry.phase = DETECTING;
      entry.result = null;
      emit();

      const env = buildEnv(baseEnv, sims[id]);
      return Capabilities.runOne(id, env).then(function (outcome) {
        if (!entry.mounted || entry.generation !== generation) {
          audit.record({
            capability: id,
            status: outcome.status,
            detail: outcome.detail,
            reason: AuditLog.LATE_AFTER_UNLOAD,
          });
          return;
        }
        entry.phase = 'done';
        entry.result = outcome;
        audit.record({
          capability: id,
          status: outcome.status,
          detail: outcome.detail,
          reason: 'detected',
        });
        emit();
      });
    }

    // Remove the capability's source object / unload the entry. Late results
    // for it become audit-only until a fresh mount re-runs the probe.
    function unload(id) {
      const entry = state[id];
      if (!entry) {
        return;
      }
      entry.mounted = false;
      entry.generation += 1;
      entry.phase = 'unloaded';
      entry.result = null;
      audit.record({
        capability: id,
        status: 'unloaded',
        detail: '来源对象已移除，卸载后到达的结果仅记入审计',
        reason: 'unload',
      });
      emit();
    }

    // Re-mount and re-detect. Nothing negative is reused from the past.
    function remount(id) {
      const entry = state[id];
      if (!entry) {
        return;
      }
      return probe(id);
    }

    // Switching simulation updates ONLY this entry and re-detects it. Real
    // source objects are never mutated; other entries do not re-run.
    function simulate(id, patch) {
      if (!state[id]) {
        throw new Error('unknown capability: ' + id);
      }
      sims[id] = Object.assign({}, sims[id], patch);
      state[id].generation += 1;
      return probe(id);
    }

    function simulationOf(id) {
      return Object.assign({}, sims[id]);
    }

    // Drop a simulation override and re-run this entry against the real
    // environment. Only the named entry is affected.
    function resetSimulation(id) {
      delete sims[id];
      state[id].generation += 1;
      return probe(id);
    }

    // Re-detect everything: the entry point for a page switch. Every prior
    // permission failure is discarded rather than cached as unsupported.
    function detectAll() {
      return Promise.all(
        Capabilities.catalog().map(function (item) {
          return probe(item.id);
        }),
      );
    }

    function subscribe(listener) {
      listeners.add(listener);
      listener(snapshot());
      return function unsubscribe() {
        listeners.delete(listener);
      };
    }

    detectAll();

    return {
      snapshot: snapshot,
      subscribe: subscribe,
      unload: unload,
      remount: remount,
      simulate: simulate,
      simulationOf: simulationOf,
      resetSimulation: resetSimulation,
      detectAll: detectAll,
      audit: audit,
    };
  }

  return { create: create, buildEnv: buildEnv, DETECTING: DETECTING };
});
