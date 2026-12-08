(function () {
  "use strict";

  function $(id) { return document.getElementById(id); }

  function createConfirmDialog(deps) {
    var els = {
      overlay: $("modal-overlay"),
      modal: $("confirm-modal"),
      close: $("modal-close"),
      cancelBtn: $("cancel-btn"),
      deferBtn: $("defer-btn"),
      confirmBtn: $("confirm-btn"),
      confirmLabel: document.querySelector("#confirm-btn .btn-label"),
      spinner: $("confirm-spinner"),
      rememberBanner: $("remember-banner"),
      rememberCheckbox: $("remember-checkbox"),
      conflictPanel: $("conflict-panel"),
      errorPanel: $("error-panel"),
      domain: $("field-domain"),
      type: $("field-type"),
      mime: $("field-mime"),
      size: $("field-size"),
      sizeBytes: $("field-size-bytes"),
      fp: $("field-fp"),
      chain: $("field-chain")
    };

    var state = { view: null, inFlight: false, idemKey: "", loading: false };

    function toast(message, kind) { deps.toast(message, kind); }

    function newIdemKey() {
      if (window.crypto && typeof crypto.randomUUID === "function") {
        return crypto.randomUUID();
      }
      return "idem-" + Date.now() + "-" + Math.random().toString(36).slice(2, 10);
    }

    function showOverlay() {
      els.overlay.hidden = false;
      document.body.style.overflow = "hidden";
    }
    function hideOverlay() {
      els.overlay.hidden = true;
      document.body.style.overflow = "";
    }

    function setBusy(busy) {
      state.inFlight = busy;
      els.confirmBtn.disabled = busy || state.loading;
      els.cancelBtn.disabled = busy || state.loading;
      els.deferBtn.disabled = busy || state.loading;
      els.close.disabled = busy || state.loading;
      els.spinner.hidden = !busy;
      if (busy) { els.confirmLabel.textContent = "处理中…"; }
      else if (!state.loading) { els.confirmLabel.textContent = "确认下载"; }
    }

    function setLoading(loading) {
      state.loading = loading;
      els.confirmBtn.disabled = loading || state.inFlight;
      els.cancelBtn.disabled = loading || state.inFlight;
      els.deferBtn.disabled = loading || state.inFlight;
      els.close.disabled = loading || state.inFlight;
      els.confirmLabel.textContent = loading ? "正在获取链接信息…" : "确认下载";
    }

    function clearPanels() {
      els.conflictPanel.hidden = true;
      els.conflictPanel.innerHTML = "";
      els.errorPanel.hidden = true;
      els.errorPanel.innerHTML = "";
    }

    function showError(err) {
      els.conflictPanel.hidden = true;
      els.errorPanel.hidden = false;
      var reason = err.reason ? "<br><span class=\"error-reason\">" + Api.escapeHtml(err.reason) + "</span>" : "";
      els.errorPanel.innerHTML =
        "<strong>" + Api.escapeHtml(err.message || "操作失败") + "</strong>" + reason;
    }

    function kindLabel(kind) {
      return { entry: "点击入口", redirect: "跳转", cdn: "最终文件" }[kind] || "来源节点";
    }

    function renderChain(chain) {
      els.chain.innerHTML = (chain || []).map(function (hop, index) {
        var last = index === chain.length - 1;
        return "<li class=\"chain-hop\">" +
          "<span class=\"chain-rail\"><span class=\"chain-dot\"></span>" +
          (last ? "" : "<span class=\"chain-line\"></span>") + "</span>" +
          "<span class=\"chain-body\">" +
            "<span class=\"chain-label\">" + Api.escapeHtml(hop.label || hop.domain) + "</span>" +
            "<span class=\"chain-kind kind-" + Api.escapeHtml(hop.kind || "") + "\">" + kindLabel(hop.kind) + "</span>" +
            "<span class=\"chain-domain\">" + Api.escapeHtml(hop.domain || "") + "</span>" +
            "<span class=\"chain-url\">" + Api.escapeHtml(hop.url || "") + "</span>" +
          "</span></li>";
      }).join("");
    }

    function versionCard(title, snap, current) {
      if (!snap) {
        return "<div class=\"conflict-version" + (current ? " current" : "") + "\"><h4>" +
          Api.escapeHtml(title) + "</h4><p>该版本详情不可用</p></div>";
      }
      var chain = snap.sourceChain || [];
      var first = chain[0] || {};
      return "<div class=\"conflict-version" + (current ? " current" : "") + "\">" +
        "<h4>" + Api.escapeHtml(title) + (current ? "（服务端当前）" : "（你打开的）") + "</h4>" +
        "<ul>" +
        "<li>域名：" + Api.escapeHtml(snap.domain) + "</li>" +
        "<li>类型：" + Api.escapeHtml(snap.fileType || snap.mime) + " (" + Api.escapeHtml(snap.mime) + ")</li>" +
        "<li>大小：" + Api.humanSize(snap.sizeBytes) + "（" + Number(snap.sizeBytes || 0).toLocaleString("zh-CN") + " B）</li>" +
        "<li>来源首跳：" + Api.escapeHtml(first.domain || "—") + "</li>" +
        "<li>来源链节点：" + chain.length + " 个</li>" +
        "</ul></div>";
    }

    function renderConflict(err) {
      els.errorPanel.hidden = true;
      var details = err.details || {};
      var yourSnap = state.view ? state.view.snapshot : null;
      var currentSnap = details.currentSnapshot || details.latestSnapshot || null;
      var yourRevision = details.yourRevision != null ? details.yourRevision
        : (state.view ? state.view.revision : "?");
      var currentRevision = details.currentRevision != null ? details.currentRevision
        : (details.latestMockRevision != null ? details.latestMockRevision : "?");
      var isSource = err.code === "SOURCE_CHANGED";
      var html = "<h3>" + (isSource ? "链接来源已变化，旧授权与旧版本已失效" : "下载意图存在并发版本冲突") + "</h3>" +
        "<p>" + Api.escapeHtml(err.message) + "</p>" +
        "<p class=\"error-reason\">" + Api.escapeHtml(err.reason || "") + "</p>" +
        "<div class=\"conflict-versions\">" +
          versionCard("版本 v" + yourRevision, yourSnap, false) +
          versionCard("版本 v" + currentRevision, currentSnap, true) +
        "</div>" +
        "<div class=\"conflict-actions\">" +
          (isSource
            ? "<button type=\"button\" class=\"btn btn-primary btn-sm\" data-conflict-action=\"refresh\">按最新来源重新获取</button>"
            : "<button type=\"button\" class=\"btn btn-primary btn-sm\" data-conflict-action=\"latest\">使用最新版本重新确认</button>") +
          "<button type=\"button\" class=\"btn btn-ghost btn-sm\" data-conflict-action=\"cancel\">取消并释放临时地址</button>" +
        "</div>";
      els.conflictPanel.innerHTML = html;
      els.conflictPanel.hidden = false;

      var latestBtn = els.conflictPanel.querySelector('[data-conflict-action="latest"]');
      if (latestBtn) { latestBtn.addEventListener("click", useLatestVersion); }
      var refreshBtn = els.conflictPanel.querySelector('[data-conflict-action="refresh"]');
      if (refreshBtn) { refreshBtn.addEventListener("click", refreshSource); }
      els.conflictPanel.querySelector('[data-conflict-action="cancel"]')
        .addEventListener("click", function () { cancel("冲突后用户选择取消，释放临时地址"); });
    }

    function renderView(view) {
      state.view = view;
      state.idemKey = newIdemKey();
      clearPanels();
      var snap = view.snapshot;
      if (!snap && view.intent && view.intent.versions && view.intent.versions.length) {
        snap = view.intent.versions[view.intent.versions.length - 1].snapshot;
        view.snapshot = snap;
      }
      els.domain.textContent = snap.domain || "—";
      els.type.textContent = snap.fileType || snap.ext || "未知类型";
      els.mime.textContent = snap.mime || "";
      els.size.textContent = Api.humanSize(snap.sizeBytes);
      els.sizeBytes.textContent = "约 " + Number(snap.sizeBytes || 0).toLocaleString("zh-CN") + " 字节";
      var fp = view.fingerprint || (view.intent && view.intent.versions &&
        view.intent.versions[view.intent.versions.length - 1].fingerprint) || "";
      els.fp.textContent = fp ? fp.slice(0, 24) + "…" : "—";
      els.fp.title = fp;
      renderChain(snap.sourceChain || []);
      var remembered = !!(view.remembered && view.remembered.status === "active");
      els.rememberBanner.hidden = !remembered;
      els.rememberCheckbox.checked = remembered;
      setLoading(false);
      setBusy(false);
    }

    function openPrepare(linkId) {
      clearPanels();
      showOverlay();
      setLoading(true);
      return Api.request("POST", "/api/intents/prepare", { linkId: linkId }, "web-dialog-prepare")
        .then(function (view) { renderView(view); return view; })
        .catch(function (err) { setLoading(false); showError(err); throw err; });
    }

    function openIntent(intentId) {
      clearPanels();
      showOverlay();
      setLoading(true);
      return Api.request("GET", "/api/intents/" + encodeURIComponent(intentId), undefined, "web-dialog-resume")
        .then(function (data) {
          var intent = data.intent;
          var version = intent.versions[intent.versions.length - 1];
          renderView({
            intent: intent, revision: intent.revision,
            snapshot: version.snapshot, fingerprint: version.fingerprint
          });
          return data;
        })
        .catch(function (err) { setLoading(false); showError(err); throw err; });
    }

    function triggerDownload(task) {
      if (!task || !task.downloadPath) { return; }
      var anchor = document.createElement("a");
      anchor.href = task.downloadPath;
      anchor.rel = "noopener";
      anchor.download = (task.attrs && task.attrs.title) || "";
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
    }

    function confirm() {
      if (state.inFlight || state.loading || !state.view || !state.view.intent) { return; }
      clearPanels();
      setBusy(true);
      var body = {
        revision: state.view.revision,
        remember: els.rememberCheckbox.checked,
        idempotencyKey: state.idemKey
      };
      Api.request("POST", "/api/intents/" + state.view.intent.id + "/confirm", body, "web-dialog-confirm")
        .then(function (result) {
          triggerDownload(result.task);
          hideOverlay();
          if (deps.onConfirmed) { deps.onConfirmed(result); }
        })
        .catch(function (err) {
          setBusy(false);
          if (err.code === "VERSION_CONFLICT" || err.code === "SOURCE_CHANGED") {
            renderConflict(err);
          } else {
            showError(err);
          }
        });
    }

    function cancel(reason) {
      if (state.inFlight || state.loading) { return Promise.resolve(); }
      var intentId = state.view && state.view.intent ? state.view.intent.id : null;
      if (!intentId) { hideOverlay(); return Promise.resolve(); }
      setBusy(true);
      return Api.request("POST", "/api/intents/" + encodeURIComponent(intentId) + "/cancel",
        { reason: reason || "用户在确认框点击取消" }, "web-dialog-cancel")
        .then(function (result) {
          hideOverlay();
          if (deps.onCanceled) { deps.onCanceled(result); }
          return result;
        })
        .catch(function (err) {
          setBusy(false);
          showError(err);
          throw err;
        });
    }

    function useLatestVersion() {
      var intentId = state.view.intent.id;
      return Api.request("GET", "/api/intents/" + encodeURIComponent(intentId), undefined, "web-conflict-resume")
        .then(function (data) {
          var intent = data.intent;
          var version = intent.versions[intent.versions.length - 1];
          renderView({ intent: intent, revision: intent.revision, snapshot: version.snapshot, fingerprint: version.fingerprint });
          toast("已切换到服务端最新版本 v" + intent.revision + "，请核对后显式确认", "info");
        })
        .catch(showError);
    }

    function defer() {
      // Explicit "handle later": keep the versioned intent and its temporary
      // address so the user can resume after changing filters. This is NOT a
      // cancel; only the cancel action releases the temporary address.
      hideOverlay();
      if (deps.onDeferred) { deps.onDeferred(state.view); }
    }

    function refreshSource() {
      var intentId = state.view.intent.id;
      setBusy(true);
      return Api.request("POST", "/api/intents/" + encodeURIComponent(intentId) + "/refresh", {}, "web-conflict-refresh")
        .then(function (view) { renderView(view); toast("已按最新来源链重建确认版本", "success"); })
        .catch(function (err) { setBusy(false); showError(err); });
    }

    function bumpCurrent() {
      if (!state.view || !state.view.intent) {
        return Promise.reject(new Error("当前没有打开的确认意图"));
      }
      var intentId = state.view.intent.id;
      return Api.request("POST", "/api/intents/" + encodeURIComponent(intentId) + "/concurrent-bump", {},
        "web-drill-conflict");
    }

    els.confirmBtn.addEventListener("click", confirm);
    els.cancelBtn.addEventListener("click", function () { cancel(); });
    els.deferBtn.addEventListener("click", defer);
    els.close.addEventListener("click", function () { cancel(); });
    els.overlay.addEventListener("click", function (event) {
      if (event.target === els.overlay) { cancel(); }
    });
    document.addEventListener("keydown", function (event) {
      if (event.key === "Escape" && !els.overlay.hidden) { cancel(); }
    });

    return {
      openPrepare: openPrepare,
      openIntent: openIntent,
      renderView: renderView,
      cancel: cancel,
      defer: defer,
      bumpCurrent: bumpCurrent,
      isOpen: function () { return !els.overlay.hidden; },
      getView: function () { return state.view; }
    };
  }

  window.createConfirmDialog = createConfirmDialog;
})();
