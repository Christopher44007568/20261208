package snapcmp

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"time"
)

const maxBodyBytes = 2 << 20

// NewRouter 组装全部 API 与静态资源路由。webFS 根目录即前端目录。
func NewRouter(svc *Service, webFS fs.FS) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/healthz", handleHealth)
	mux.HandleFunc("GET /api/integration/version", handleVersion(svc))
	mux.HandleFunc("POST /api/integration/version/bump", handleVersionBump(svc))
	mux.HandleFunc("POST /api/integration/version/reset", handleVersionReset(svc))
	mux.HandleFunc("GET /api/integration/test-response", handleTestResponse(svc))
	mux.HandleFunc("POST /api/integration/compare", handleCompare(svc))
	mux.HandleFunc("POST /api/integration/runs", handleCreateRun(svc))
	mux.HandleFunc("GET /api/integration/runs/{id}", handleGetRun(svc))
	mux.HandleFunc("POST /api/integration/runs/{id}/cancel", handleCancelRun(svc))
	mux.HandleFunc("POST /api/snapshots/validate", handleValidate)
	mux.HandleFunc("POST /api/diff", handleDiff)

	if webFS != nil {
		mux.Handle("GET /", http.FileServer(http.FS(webFS)))
	}

	return logging(recoverer(mux))
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "service": "snapcmp"})
}

func handleVersion(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"version": svc.CurrentVersion()})
	}
}

func handleVersionBump(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"version": svc.BumpVersion()})
	}
}

func handleVersionReset(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"version": svc.ResetVersion()})
	}
}

func handleTestResponse(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if delay := r.URL.Query().Get("delay_ms"); delay != "" {
			if ms, err := strconv.Atoi(delay); err == nil && ms > 0 {
				if ms > 3000 {
					ms = 3000
				}
				if err := waitCtx(r.Context(), time.Duration(ms)*time.Millisecond); err != nil {
					return // 客户端独立取消，连接已断开，不再写响应
				}
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Test-Response", "fixed-page-state-fixture")
		_, _ = w.Write(svc.FixtureBytes())
	}
}

type compareRequest struct {
	BaseVersion string `json:"baseVersion"`
}

func handleCompare(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req compareRequest
		if r.Body != nil {
			_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req)
		}
		result, current, err := svc.CompareNow(req.BaseVersion)
		if err != nil {
			writeVersionConflict(w, err, current)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok", "version": current, "result": result,
		})
	}
}

func handleCreateRun(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req compareRequest
		if r.Body != nil {
			dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
			_ = dec.Decode(&req)
		}
		run, err := svc.CreateRun(req.BaseVersion)
		if err != nil {
			writeVersionConflict(w, err, svc.CurrentVersion())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"status": "running", "run": run.DTO()})
	}
}

func handleGetRun(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, ok := svc.GetRun(r.PathValue("id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"status": "not_found", "error": ErrRunNotFound.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": run.DTO().Status, "run": run.DTO()})
	}
}

func handleCancelRun(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := svc.CancelRun(id); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"status": "not_found", "error": err.Error()})
			return
		}
		run, _ := svc.GetRun(id)
		writeJSON(w, http.StatusOK, map[string]any{"status": "cancel_requested", "run": run.DTO()})
	}
}

func handleValidate(w http.ResponseWriter, r *http.Request) {
	raw, err := readBody(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok": false, "issues": []FieldIssue{{Path: "$", Code: "read_error", Message: err.Error()}},
		})
		return
	}
	result := ValidateJSON(raw)
	status := http.StatusOK
	if len(result.Issues) > 0 {
		// 结构能解析但字段损坏时仍返回 200，校验结果本身是正常业务数据；
		// 调用方需要硬失败时可使用 ?strict=1。
		if r.URL.Query().Get("strict") == "1" {
			status = http.StatusUnprocessableEntity
		}
	}
	writeJSON(w, status, result)
}

type diffRequest struct {
	Base json.RawMessage `json:"base"`
	Head json.RawMessage `json:"head"`
}

func handleDiff(w http.ResponseWriter, r *http.Request) {
	raw, err := readBody(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"status": "bad_request", "error": err.Error()})
		return
	}
	var req diffRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"status": "bad_request", "error": "请求体不是合法 JSON：" + err.Error()})
		return
	}
	baseDoc := decodeDoc(req.Base, "base")
	headDoc := decodeDoc(req.Head, "head")
	baseVal := ValidateDocument(baseDoc)
	headVal := ValidateDocument(headDoc)
	baseRec := recordFromValidation("base", "基线", baseDoc, baseVal)
	headRec := recordFromValidation("head", "对照", headDoc, headVal)
	result := DiffRecords(baseRec, headRec)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"result":         result,
		"baseValidation": baseVal,
		"headValidation": headVal,
	})
}

// decodeDoc 把嵌套的快照文档解析成 any；空体给空对象以触发逐字段缺失定位。
func decodeDoc(raw json.RawMessage, fallbackID string) any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return map[string]any{"state": map[string]any{}}
	}
	return doc
}

func recordFromValidation(id, label string, doc any, v ValidationResult) SnapshotRecord {
	rec := SnapshotRecord{
		ID: id, Label: label, Schema: SchemaVersion, Source: "api",
		State: v.State, Issues: v.Issues, CorruptPaths: v.CorruptPaths,
	}
	if root, ok := doc.(map[string]any); ok {
		if s, ok := root["id"].(string); ok && s != "" {
			rec.ID = s
		}
		if l, ok := root["label"].(string); ok && l != "" {
			rec.Label = l
		}
		if t, ok := root["createdAt"].(string); ok && t != "" {
			rec.CreatedAt = t
		}
	}
	return rec
}

func writeVersionConflict(w http.ResponseWriter, err error, current string) {
	var vc *VersionConflictError
	if errors.As(err, &vc) {
		writeJSON(w, http.StatusConflict, map[string]any{
			"status":         "version_conflict",
			"error":          vc.Error(),
			"baseVersion":    vc.Base,
			"currentVersion": vc.Current,
		})
		return
	}
	writeJSON(w, http.StatusConflict, map[string]string{
		"status": "version_conflict", "error": err.Error(), "currentVersion": current,
	})
}

func readBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	return io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// statusWriter 捕获响应状态码用于访问日志。
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if r.URL.Path != "/api/healthz" {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), sw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"status": "error", "error": "服务器内部错误"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
