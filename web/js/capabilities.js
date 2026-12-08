/*
 * Capability detection for the browser capability matrix.
 *
 * A probe never collapses distinct failure modes into one "unsupported"
 * answer. The result status is always one of:
 *   SUPPORTED          - the API exists and is usable right now
 *   PERMISSION_DENIED  - the API exists but the user/browser rejected access
 *   INSECURE_CONTEXT   - the API exists but requires a secure context
 *   UNSUPPORTED        - the API is genuinely absent
 *
 * This module is environment-agnostic: every probe takes the host object
 * (window), navigator and document explicitly so the same code runs in the
 * browser and under Node with synthetic environments.
 */
(function (root, factory) {
  const api = factory();
  if (typeof module === 'object' && module.exports) {
    module.exports = api;
  } else {
    root.Capabilities = api;
  }
})(typeof self !== 'undefined' ? self : this, function () {
  'use strict';

  const STATUS = Object.freeze({
    SUPPORTED: 'supported',
    PERMISSION_DENIED: 'permission-denied',
    INSECURE_CONTEXT: 'insecure-context',
    UNSUPPORTED: 'unsupported',
  });

  function result(status, detail, fallback) {
    return { status, detail: detail || '', fallback: fallback || '' };
  }

  function isSecureContextLike(env) {
    if (typeof env.window.isSecureContext === 'boolean') {
      return env.window.isSecureContext;
    }
    return true;
  }

  // Query Permissions API without ever treating an unavailable/unknown
  // permission descriptor as a denial.
  async function permissionState(env, name) {
    const permissions = env.navigator && env.navigator.permissions;
    if (!permissions || typeof permissions.query !== 'function') {
      return 'unknown';
    }
    try {
      const settled = await permissions.query({ name });
      return settled && settled.state ? settled.state : 'unknown';
    } catch (_err) {
      // Throwing here means "descriptor not understood", never "denied".
      return 'unknown';
    }
  }

  function makeElement(env) {
    try {
      return env.document.createElement('div');
    } catch (_err) {
      return null;
    }
  }

  const probes = {
    // Popover API (HTML attribute + showPopover/hidePopover).
    popover: {
      label: '弹层 Popover API',
      fallback: '使用手动定位的绝对定位浮层 + focus trap 自行实现',
      async run(env) {
        const element = makeElement(env);
        const hasApi =
          element !== null &&
          typeof element.showPopover === 'function' &&
          typeof element.hidePopover === 'function';
        if (!hasApi) {
          return result(STATUS.UNSUPPORTED, 'HTMLElement.showPopover 不存在', this.fallback);
        }
        return result(STATUS.SUPPORTED, '支持 popover 属性与 showPopover()');
      },
    },

    // Async Clipboard API. navigator.clipboard may be undefined outside a
    // secure context, so context is checked before existence.
    clipboard: {
      label: '剪切板 Async Clipboard API',
      fallback: '降级到 document.execCommand("copy"/"paste") 或隐藏 textarea 方案',
      async run(env) {
        if (!isSecureContextLike(env)) {
          return result(
            STATUS.INSECURE_CONTEXT,
            '非安全上下文，navigator.clipboard 被浏览器隐藏',
            this.fallback,
          );
        }
        const clipboard = env.navigator && env.navigator.clipboard;
        if (!clipboard || typeof clipboard.readText !== 'function') {
          return result(STATUS.UNSUPPORTED, 'navigator.clipboard 不存在', this.fallback);
        }
        const state = await permissionState(env, 'clipboard-read');
        if (state === 'denied') {
          return result(
            STATUS.PERMISSION_DENIED,
            'clipboard-read 权限被拒绝，API 本身仍然存在',
            this.fallback,
          );
        }
        return result(STATUS.SUPPORTED, 'clipboard.readText/writeText 可用，权限状态: ' + state);
      },
    },

    // Screen Orientation API.
    orientation: {
      label: '方向 Screen Orientation API',
      fallback: '监听 window resize/orientationchange 并读取 window.orientation 兜底',
      async run(env) {
        const orientation =
          env.screen && env.screen.orientation
            ? env.screen.orientation
            : env.navigator && env.navigator.msOrientation;
        if (!orientation || typeof orientation.lock !== 'function') {
          return result(
            STATUS.UNSUPPORTED,
            'screen.orientation 或 lock() 不存在',
            this.fallback,
          );
        }
        const state = await permissionState(env, 'orientation');
        if (state === 'denied') {
          return result(
            STATUS.PERMISSION_DENIED,
            'orientation 权限被拒绝（lock 通常还要求全屏），API 仍然存在',
            this.fallback,
          );
        }
        try {
          // A probe lock on a detached element is expected to throw; we only
          // classify, never actually change the user's orientation.
          if (typeof orientation.type === 'string' && orientation.type.length > 0) {
            return result(STATUS.SUPPORTED, '当前方向: ' + orientation.type);
          }
          return result(STATUS.SUPPORTED, 'screen.orientation.lock/unlock 可用');
        } catch (err) {
          return classifyError(err, this.fallback);
        }
      },
    },

    // Fullscreen API, including vendor-prefixed entry points.
    fullscreen: {
      label: '全屏 Fullscreen API',
      fallback: '使用放大到视口的固定定位容器模拟全屏，并提示用户按 F11',
      async run(env) {
        const doc = env.document;
        const element = makeElement(env);
        const request =
          element &&
          (element.requestFullscreen ||
            element.webkitRequestFullscreen ||
            element.mozRequestFullScreen ||
            element.msRequestFullscreen);
        if (!request || typeof doc.exitFullscreen !== 'function') {
          return result(STATUS.UNSUPPORTED, 'requestFullscreen/exitFullscreen 不存在', this.fallback);
        }
        const state = await permissionState(env, 'fullscreen');
        if (state === 'denied') {
          return result(
            STATUS.PERMISSION_DENIED,
            'fullscreen 权限被拒绝，API 仍然存在',
            this.fallback,
          );
        }
        return result(STATUS.SUPPORTED, '全屏 API 可用（含前缀兼容），权限状态: ' + state);
      },
    },

    // Observer family: IntersectionObserver, MutationObserver, ResizeObserver.
    observers: {
      label: '观察器 Observer API（Intersection/Mutation/Resize）',
      fallback: '改用 scroll/resize 事件轮询 getBoundingClientRect 与定时 DOM 比对',
      async run(env) {
        const present = [];
        const absent = [];
        [
          ['IntersectionObserver', env.window.IntersectionObserver],
          ['MutationObserver', env.window.MutationObserver],
          ['ResizeObserver', env.window.ResizeObserver],
        ].forEach(function ([name, ctor]) {
          if (typeof ctor === 'function') {
            present.push(name);
          } else {
            absent.push(name);
          }
        });
        if (present.length === 0) {
          return result(STATUS.UNSUPPORTED, '三种 Observer 构造函数均不存在', this.fallback);
        }
        if (absent.length > 0) {
          return result(
            STATUS.SUPPORTED,
            '可用: ' + present.join(', ') + '；缺失: ' + absent.join(', '),
          );
        }
        return result(STATUS.SUPPORTED, 'Intersection/Mutation/Resize Observer 全部可用');
      },
    },
  };

  // Map a thrown DOMException to the correct status. A security error means
  // the API exists but access was refused; it must never be reported as absent.
  function classifyError(err, fallback) {
    const name = (err && err.name) || '';
    if (name === 'SecurityError' || name === 'NotAllowedError') {
      return result(STATUS.PERMISSION_DENIED, '抛出 ' + name + '：访问被拒绝，API 仍存在', fallback);
    }
    if (name === 'TypeError') {
      return result(STATUS.UNSUPPORTED, '抛出 TypeError：接口缺失', fallback);
    }
    return result(STATUS.PERMISSION_DENIED, '运行时被拒绝（' + name + '），API 仍存在', fallback);
  }

  const ORDER = ['popover', 'clipboard', 'orientation', 'fullscreen', 'observers'];

  function catalog() {
    return ORDER.map(function (id) {
      return { id: id, label: probes[id].label, fallback: probes[id].fallback };
    });
  }

  // Run a single probe. Any thrown error is classified rather than leaked.
  async function runOne(id, env) {
    const probe = probes[id];
    if (!probe) {
      throw new Error('unknown capability: ' + id);
    }
    try {
      return await probe.run(env);
    } catch (err) {
      return classifyError(err, probe.fallback);
    }
  }

  // Run every probe. This module never caches results across page switches.
  async function runAll(env) {
    const outcomes = {};
    await Promise.all(
      ORDER.map(async function (id) {
        outcomes[id] = await runOne(id, env);
      }),
    );
    return outcomes;
  }

  function defaultEnv() {
    return {
      window: typeof self !== 'undefined' ? self : globalThis,
      navigator: typeof navigator !== 'undefined' ? navigator : {},
      document: typeof document !== 'undefined' ? document : {},
      screen: typeof screen !== 'undefined' ? screen : {},
    };
  }

  return {
    STATUS: STATUS,
    catalog: catalog,
    runOne: runOne,
    runAll: runAll,
    defaultEnv: defaultEnv,
    classifyError: classifyError,
  };
});
