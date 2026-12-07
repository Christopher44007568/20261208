package main

import (
	"encoding/json"
	"net/http"
)

type Handlers struct {
	Store *Store
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (h *Handlers) Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"schemaVersion": schemaVersion,
	})
}

func (h *Handlers) Ingest(w http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "POST required",
		})
		return
	}
	var envelope IngestEnvelope
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		// Malformed payload: reject explicitly instead of counting success.
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON envelope: " + err.Error(),
			"code":  "AUDIT_VALIDATION_FAILED",
		})
		return
	}
	report := h.Store.Ingest(envelope)
	status := http.StatusOK
	if report.Rejected > 0 && report.Upserted == 0 {
		status = http.StatusUnprocessableEntity
	}
	writeJSON(w, status, report)
}

func (h *Handlers) Diagnostics(w http.ResponseWriter, request *http.Request) {
	statusFilter := request.URL.Query().Get("status")
	taskFilter := request.URL.Query().Get("taskId")
	diagnostics := h.Store.List(statusFilter, taskFilter)
	writeJSON(w, http.StatusOK, map[string]any{
		"schemaVersion": schemaVersion,
		"count":         len(diagnostics),
		"diagnostics":   diagnostics,
	})
}

func (h *Handlers) Recoverable(w http.ResponseWriter, request *http.Request) {
	kind := request.URL.Query().Get("kind")
	writeJSON(w, http.StatusOK, map[string]any{
		"queueStatus": h.Store.QueueStatus(),
		"items":       h.Store.Queue(kind),
	})
}

func (h *Handlers) Enqueue(w http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{
			"error": "POST required",
		})
		return
	}
	var item RecoverableItem
	if err := json.NewDecoder(request.Body).Decode(&item); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON: " + err.Error(),
		})
		return
	}
	if item.Code == "" {
		item.Code = "AUDIT_DEPENDENCY_MISSING"
	}
	kind := "recoverable"
	if item.Code == "AUDIT_VALIDATION_FAILED" {
		kind = "invalid"
	}
	h.Store.EnqueueRecoverable(item, kind)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"queued":      true,
		"kind":        kind,
		"queueStatus": h.Store.QueueStatus(),
	})
}

func (h *Handlers) Snapshot(w http.ResponseWriter, _ *http.Request) {
	diagnostics := h.Store.List("", "")
	writeJSON(w, http.StatusOK, map[string]any{
		"schemaVersion": schemaVersion,
		"generatedAt":   nowUTC(),
		"count":         len(diagnostics),
		"diagnostics":   diagnostics,
	})
}

func (h *Handlers) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", h.Health)
	mux.HandleFunc("/ingest", h.Ingest)
	mux.HandleFunc("/diagnostics", h.Diagnostics)
	mux.HandleFunc("/recoverable", h.Recoverable)
	mux.HandleFunc("/enqueue", h.Enqueue)
	mux.HandleFunc("/snapshot", h.Snapshot)
	return mux
}
