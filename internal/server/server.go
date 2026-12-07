// Package server implements the local Go debug service for the audio
// parameter transition orchestrator. It serves versioned transition data,
// test tones, the processing-module manifest and static front-end assets.
package server

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"time"

	"audio-orchestrator/internal/tone"
)

//go:embed all:web
var webFS embed.FS

// New builds the HTTP handler with every route wired up.
func New() (http.Handler, error) {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", handleHealth)
	mux.HandleFunc("GET /api/transitions", handleTransitions)
	mux.HandleFunc("GET /api/sources", handleSources)
	mux.HandleFunc("GET /api/processing-module", handleProcessingModule)
	mux.HandleFunc("GET /audio/src-a.wav", toneHandler(tone.Sine(440)))
	mux.HandleFunc("GET /audio/src-b.wav", toneHandler(tone.TremoloMix(220, 330, 6)))

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /", http.FileServerFS(static))

	return withCommonHeaders(mux), nil
}

type healthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Time    string `json:"time"`
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{
		Status:  "ok",
		Service: "audio-transition-orchestrator",
		Time:    time.Now().UTC().Format(time.RFC3339),
	})
}

func handleTransitions(w http.ResponseWriter, r *http.Request) {
	version := r.URL.Query().Get("version")
	if version == "" {
		writeError(w, http.StatusBadRequest, "missing_version",
			"请求缺少 version 查询参数，无法返回与请求版本对应的过渡数据")
		return
	}
	cfg, ok := transitionConfigs[version]
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown_version",
			"不支持的请求版本 "+version+"，当前仅支持 v1、v2")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func handleSources(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sources": sources})
}

// moduleScenarios simulates processing-module load outcomes. The default
// scenario resolves; fail_* scenarios exercise the conservative bypass.
var moduleScenarios = map[string]map[string]any{
	"ok": {
		"status":  "loaded",
		"module":  "param-processor",
		"worklet": "/js/param-processor.js",
		"reason":  "",
	},
	"fail_init": {
		"status": "failed",
		"module": "param-processor",
		"reason": "处理模块初始化失败：AudioWorklet 节点构造抛出异常，已切换到保守旁路模式",
	},
	"fail_manifest": {
		"status": "failed",
		"module": "param-processor",
		"reason": "处理模块清单缺失：服务端未找到模块描述，已切换到保守旁路模式",
	},
}

func handleProcessingModule(w http.ResponseWriter, r *http.Request) {
	scenario := r.URL.Query().Get("scenario")
	if scenario == "" {
		scenario = "ok"
	}
	payload, ok := moduleScenarios[scenario]
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown_scenario",
			"未知的处理模块场景 "+scenario+"，可选 ok、fail_init、fail_manifest")
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func toneHandler(samples []float64) http.HandlerFunc {
	body := tone.WAV(samples)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(body)
	}
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func withCommonHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}
