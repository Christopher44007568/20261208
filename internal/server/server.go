// Package server wires the mock bilingual-sync API and the embedded web UI.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"bilingualsync/internal/model"
	"bilingualsync/internal/seed"
	"bilingualsync/internal/store"
	"bilingualsync/internal/sync"
)

// Handler bundles dependencies for HTTP handlers.
type Handler struct {
	Store  *store.Store
	Engine *sync.Engine
	Assets fs.FS
}

// New builds a Handler. assets is the rooted web filesystem (index.html at
// its root) used when no external web directory is configured.
func New(st *store.Store, assets fs.FS) *Handler {
	return &Handler{Store: st, Engine: sync.New(st), Assets: assets}
}

// Routes returns the configured http.Handler.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", h.handleHealth)
	mux.HandleFunc("GET /api/document", h.handleDocument)
	mux.HandleFunc("POST /api/sync", h.handleSync)
	mux.HandleFunc("GET /api/runs", h.handleRuns)
	mux.HandleFunc("GET /api/requests", h.handleRequests)
	mux.HandleFunc("GET /api/checkpoints", h.handleCheckpoints)
	mux.HandleFunc("GET /api/state", h.handleState)
	mux.HandleFunc("POST /api/reset", h.handleReset)

	mux.Handle("GET /", h.staticHandler())

	return h.withProvenance(mux)
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"service": "bilingual-sync-mock-api",
		"time":    store.Now(),
	})
}

func (h *Handler) handleDocument(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, seed.Document())
}

func (h *Handler) handleSync(w http.ResponseWriter, r *http.Request) {
	var req model.SyncRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_JSON", "请求体不是合法 JSON: "+err.Error())
		return
	}
	if strings.TrimSpace(req.Source.App) == "" {
		if headerSource := sourceFromHeaders(r); headerSource != nil {
			req.Source = *headerSource
		}
	}
	run, err := h.Engine.Execute(req)
	if err != nil {
		if errors.Is(err, sync.ErrEmptyItems) {
			writeError(w, http.StatusBadRequest, sync.CodeEmptyItems, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "SYNC_FAILED", err.Error())
		return
	}
	setCallMeta(r, func(m *callMeta) {
		src := req.Source
		if src.App == "" {
			if headerSource := sourceFromHeaders(r); headerSource != nil {
				src = *headerSource
			}
		}
		m.source = &src
		m.runID = run.ID
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "run": run})
}

func (h *Handler) handleRuns(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"runs": h.Store.Runs()})
}

func (h *Handler) handleRequests(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"requests": h.Store.Requests()})
}

func (h *Handler) handleCheckpoints(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"checkpoints": h.Store.Checkpoints()})
}

func (h *Handler) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, model.StateResponse{
		Runs:        h.Store.Runs(),
		Requests:    h.Store.Requests(),
		Checkpoints: h.Store.Checkpoints(),
		ItemRecords: h.Store.ItemRecords(),
	})
}

func (h *Handler) handleReset(w http.ResponseWriter, r *http.Request) {
	h.Store.Reset()
	doc := seed.Document()
	writeJSON(w, http.StatusOK, model.ResetResponse{
		OK:       true,
		ResetAt:  store.Now(),
		Document: doc,
		Cleared:  []string{"requests", "runs", "itemRecords", "checkpoints"},
	})
}

func (h *Handler) staticHandler() http.Handler {
	if h.Assets == nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServer(http.FS(h.Assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "未知 API 路径: "+r.URL.Path)
			return
		}
		// Security headers for the local editor.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		fileServer.ServeHTTP(w, r)
	})
}

// ---- provenance middleware -------------------------------------------------

type callMeta struct {
	source *model.Source
	runID  string
}

type metaKeyType struct{}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func setCallMeta(r *http.Request, mutate func(*callMeta)) {
	if m, ok := r.Context().Value(metaKeyType{}).(*callMeta); ok && m != nil {
		mutate(m)
	}
}

func (h *Handler) withProvenance(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions && strings.HasPrefix(r.URL.Path, "/api/") {
			writeCORS(w)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeCORS(w)
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		meta := &callMeta{}
		ctx := context.WithValue(r.Context(), metaKeyType{}, meta)
		start := time.Now()
		next.ServeHTTP(rec, r.WithContext(ctx))
		entry := model.RequestLog{
			Method:     r.Method,
			Path:       r.URL.Path,
			Status:     rec.status,
			DurationMS: time.Since(start).Milliseconds(),
			Source:     sourceFromHeaders(r),
			RunID:      meta.runID,
		}
		if meta.source != nil {
			entry.Source = meta.source
		}
		h.Store.AddRequest(entry)
	})
}

func writeCORS(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type,X-BSE-App,X-BSE-Client-Id,X-BSE-Session-Id,X-BSE-User,X-BSE-Entry")
}

func sourceFromHeaders(r *http.Request) *model.Source {
	src := model.Source{
		App:       r.Header.Get("X-BSE-App"),
		ClientID:  r.Header.Get("X-BSE-Client-Id"),
		SessionID: r.Header.Get("X-BSE-Session-Id"),
		User:      r.Header.Get("X-BSE-User"),
		Entry:     r.Header.Get("X-BSE-Entry"),
	}
	if src.App == "" && src.ClientID == "" && src.SessionID == "" && src.User == "" && src.Entry == "" {
		return nil
	}
	if src.App == "" {
		src.App = "http-client"
	}
	return &src
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		log.Printf("json encode error: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": map[string]string{"code": code, "message": message},
	})
}
