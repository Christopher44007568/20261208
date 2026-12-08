// 浏览器环境适配器：把平台 API 包装成加载器所需的 env。
import { DegradationLoader } from './degradation-loader.js';

export function createBrowserLoader() {
  const env = {
    customElements: window.customElements,
    document,
    fetch: (...args) => fetch(...args),
    now: () => Date.now(),
    HTMLElement: window.HTMLElement,
    visibilityState: () => document.visibilityState,
    importModule: (href) => import(/* @vite-ignore */ href),
  };

  const loader = new DegradationLoader(env);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') {
      loader.handleVisible();
    }
  });
  return loader;
}
