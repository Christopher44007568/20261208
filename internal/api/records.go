package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"preview-isolator/internal/store"
)

func (s *Server) handleListRecords(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	records := s.store.ListRecords(store.RecordFilter{
		RequestID:  q.Get("requestId"),
		TemplateID: q.Get("templateId"),
		Limit:      limit,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"records":  records,
		"readOnly": true,
	})
}

func (s *Server) handleGetRecord(w http.ResponseWriter, r *http.Request) {
	rec, ok := s.store.GetRecord(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "record not found")
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func decodeJSONBody(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(v)
}
