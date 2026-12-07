// 冻结分析探针：只旁路观察业务组件树发出的事件并上报给 Go 请求处理器，
// 自身不渲染任何业务 DOM，也不影响业务渲染结果。
(function (global) {
  "use strict";

  class FreezeProbe {
    constructor(apiBase) {
      this.apiBase = apiBase || "/api";
      this.sessionId = null;
      this.renderCounts = new Map(); // component -> render count（当前会话内）
    }

    // 切换场景时创建新会话，探针计数随之归零。
    async openSession(scene) {
      const resp = await fetch(this.apiBase + "/sessions", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ scene }),
      });
      const body = await resp.json();
      if (body.status !== "created") {
        throw new Error("创建会话失败: " + (body.error || body.status));
      }
      this.sessionId = body.session.id;
      this.renderCounts.clear();
      return body.session;
    }

    // 业务渲染入口旁路调用：仅计数，不返回任何渲染内容。
    observeRender(component) {
      this.renderCounts.set(component, (this.renderCounts.get(component) || 0) + 1);
    }

    snapshotCounts(components) {
      const out = {};
      for (const name of components) {
        out[name] = this.renderCounts.get(name) || 0;
      }
      return out;
    }

    // 上报一次“更新未传播到子组件”的冻结分析。
    // 相同来源在同一会话内只会对应一个结果（服务端去重）。
    async reportFreeze(analysis) {
      const resp = await fetch(
        this.apiBase + "/sessions/" + this.sessionId + "/records",
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(analysis),
        }
      );
      return resp.json(); // { status: "created" | "deduplicated", record }
    }

    async listRecords() {
      const resp = await fetch(
        this.apiBase + "/sessions/" + this.sessionId + "/records"
      );
      return resp.json(); // { status: "ok", records: [...] } 按调用先后
    }

    async submitRecompute(recordId, compare) {
      const resp = await fetch(
        this.apiBase + "/sessions/" + this.sessionId + "/records/" + recordId + "/recompute",
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(compare),
        }
      );
      return resp.json(); // { status: "recomputed", record }
    }

    async fixReasons(recordId, reasonIds) {
      const resp = await fetch(
        this.apiBase + "/sessions/" + this.sessionId + "/records/" + recordId + "/fix",
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ reasonIds }),
        }
      );
      return resp.json(); // { status: "fixed", record }（旧原因保留在 history）
    }
  }

  global.FreezeProbe = FreezeProbe;
})(window);
