package api

import (
	"errors"
	"net/http"

	"headermap/internal/mapping"
)

type bindingsReq struct {
	Bindings []mapping.Binding `json:"bindings"`
}

type reorderReq struct {
	OrderedLeafIDs []string `json:"orderedLeafIds"`
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req bindingsReq
	if err := decode(r, &req); err != nil {
		s.writeErr(w, r, http.StatusBadRequest, err)
		return
	}
	report, err := s.Store.Preview(req.Bindings)
	if err != nil {
		s.writeErr(w, r, http.StatusBadRequest, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, report)
}

func (s *Server) handleApply(w http.ResponseWriter, r *http.Request) {
	var req bindingsReq
	if err := decode(r, &req); err != nil {
		s.writeErr(w, r, http.StatusBadRequest, err)
		return
	}
	source, entryID := meta(r)
	report, view, err := s.Store.Apply(req.Bindings, source, entryID)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, mapping.ErrConflicts) {
			// Keep the report so the UI can still render the affected fields.
			s.Store.RecordRequest(r.Method, r.URL.Path, source, entryID, http.StatusConflict, err.Error())
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusConflict)
			_ = encodeConflict(w, err, report)
			return
		}
		s.writeErr(w, r, status, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, view)
}

func (s *Server) handleReorder(w http.ResponseWriter, r *http.Request) {
	var req reorderReq
	if err := decode(r, &req); err != nil {
		s.writeErr(w, r, http.StatusBadRequest, err)
		return
	}
	view, err := s.Store.Reorder(req.OrderedLeafIDs)
	if err != nil {
		s.writeErr(w, r, http.StatusBadRequest, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, view)
}

func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request) {
	view, err := s.Store.Undo()
	if err != nil {
		s.writeErr(w, r, http.StatusConflict, err)
		return
	}
	s.writeJSON(w, r, http.StatusOK, view)
}

func encodeConflict(w http.ResponseWriter, err error, report mapping.Report) error {
	type payload struct {
		Error  string         `json:"error"`
		Reason string         `json:"reason"`
		Report mapping.Report `json:"report"`
	}
	return jsonEncode(w, payload{
		Error:  http.StatusText(http.StatusConflict),
		Reason: err.Error(),
		Report: report,
	})
}
