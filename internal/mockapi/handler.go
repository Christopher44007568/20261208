package mockapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"download-intent-confirmer/internal/intent"
)

const (
	HeaderRequestSource  = "X-Request-Source"
	HeaderBrowserReferer = "X-Browser-Referer"
)

// NewHandler builds the standalone mock API handler with source-request
// recording and structured error reasons. All routes live under /mockapi.
func NewHandler(store *Store) http.Handler {
	mux := http.NewServeMux()
	RegisterRoutes(mux, store)
	return sourceRecorder(store, mux)
}

// RegisterRoutes registers the mock API routes on an existing mux.
func RegisterRoutes(mux *http.ServeMux, store *Store) {
	mux.HandleFunc("GET /mockapi/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok", "service": "download-intent-mock-api", "time": store.now(),
		})
	})

	mux.HandleFunc("GET /mockapi/links", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"links": store.Links()})
	})

	mux.HandleFunc("GET /mockapi/links/{id}/meta", func(w http.ResponseWriter, r *http.Request) {
		if err := sleepLatency(r, store); err != nil {
			return
		}
		if store.GetScenario().Mode == ScenarioFailMeta {
			writeAppError(w, intent.NewError(
				intent.CodeUpstreamFailure, "Mock 元数据接口异常",
				"演练场景 fail-meta：链接元数据服务返回故障；请在演练控制中恢复 Mock 后重试",
				http.StatusInternalServerError,
			).WithDetails(map[string]any{"scenario": ScenarioFailMeta, "linkId": r.PathValue("id")}))
			return
		}
		snapshot, ok := store.EffectiveSnapshot(r.PathValue("id"))
		if !ok {
			writeAppError(w, intent.NewError(intent.CodeNotFound, "链接元数据不存在",
				"目录中没有链接 ID："+r.PathValue("id"), http.StatusNotFound))
			return
		}
		w.Header().Set("X-Mock-Revision", formatSeq(snapshot.Revision))
		writeJSON(w, http.StatusOK, snapshot)
	})

	mux.HandleFunc("POST /mockapi/downloads/tokens", func(w http.ResponseWriter, r *http.Request) {
		if err := sleepLatency(r, store); err != nil {
			return
		}
		var req struct {
			LinkID   string `json:"linkId"`
			Revision int64  `json:"revision"`
		}
		if !decodeJSON(w, r, &req) {
			return
		}
		if strings.TrimSpace(req.LinkID) == "" {
			writeAppError(w, intent.NewError(intent.CodeBadRequest, "缺少 linkId",
				"申请临时下载地址必须提供链接 ID", http.StatusBadRequest))
			return
		}
		if store.GetScenario().Mode == ScenarioFailToken {
			writeAppError(w, intent.NewError(
				intent.CodeUpstreamFailure, "Mock 临时地址签发失败",
				"演练场景 fail-token：下载网关拒绝签发临时地址；未产生任何下载入口",
				http.StatusInternalServerError,
			).WithDetails(map[string]any{"scenario": ScenarioFailToken, "linkId": req.LinkID}))
			return
		}
		token, appErr := store.MintToken(req.LinkID, req.Revision)
		if appErr != nil {
			writeAppError(w, appErr)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"token": token})
	})

	mux.HandleFunc("POST /mockapi/tokens/{id}/release", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Reason string `json:"reason"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		token, ok := store.Release(r.PathValue("id"), req.Reason)
		if !ok {
			writeAppError(w, intent.NewError(intent.CodeNotFound, "临时地址不存在",
				"要释放的临时令牌 ID 无效："+r.PathValue("id"), http.StatusNotFound))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"tokenId": token.ID, "released": true,
			"releasedAt": token.ReleasedAt, "releaseReason": token.ReleaseReason,
		})
	})

	mux.HandleFunc("GET /mockapi/t/{value}", func(w http.ResponseWriter, r *http.Request) {
		serveTokenContent(w, r, store)
	})

	mux.HandleFunc("GET /mockapi/requests", func(w http.ResponseWriter, r *http.Request) {
		records := store.Requests()
		reversed := make([]RequestRecord, 0, len(records))
		for i := len(records) - 1; i >= 0; i-- {
			reversed = append(reversed, records[i])
		}
		writeJSON(w, http.StatusOK, map[string]any{"requests": reversed, "count": len(reversed)})
	})

	mux.HandleFunc("GET /mockapi/scenario", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, store.GetScenario())
	})

	mux.HandleFunc("POST /mockapi/scenario", func(w http.ResponseWriter, r *http.Request) {
		var scenario Scenario
		if !decodeJSON(w, r, &scenario) {
			return
		}
		if !validScenarioMode(scenario.Mode) {
			writeAppError(w, intent.NewError(intent.CodeBadRequest, "未知演练场景",
				"支持的场景：ok / fail-meta / fail-token / source-changed / latency", http.StatusBadRequest))
			return
		}
		if scenario.Mode != ScenarioLatency {
			scenario.LatencyMS = 0
		}
		writeJSON(w, http.StatusOK, store.SetScenario(scenario))
	})

	mux.HandleFunc("POST /mockapi/scenario/reset", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, store.ResetScenario())
	})
}

func validScenarioMode(mode string) bool {
	switch mode {
	case ScenarioOK, ScenarioFailMeta, ScenarioFailToken, ScenarioSourceChanged, ScenarioLatency:
		return true
	}
	return false
}
