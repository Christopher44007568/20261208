package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"svg-sanitizer/internal/storage"
)

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	recs, err := s.store.List()
	if err != nil {
		if errors.Is(err, storage.ErrFault) {
			writeFault(w, err)
			return
		}
		writeFault(w, err)
		return
	}
	views := make([]recordView, 0, len(recs))
	for _, rec := range recs {
		views = append(views, s.toView(rec))
	}
	writeJSON(w, http.StatusOK, envelope{OK: true, Records: views})
}

func (s *Server) handleGet(w http.ResponseWriter, r *http.Request) {
	rec, err := s.store.Get(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			writeJSON(w, http.StatusNotFound, envelope{
				OK: false, Code: "not_found",
				Error: "no record exists for this id"})
			return
		}
		writeFault(w, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{OK: true, Record: s.toView(rec)})
}

func (s *Server) handleTransition(target storage.Status) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		rec, err := s.store.Get(id)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				writeJSON(w, http.StatusNotFound, envelope{
					OK: false, Code: "not_found",
					Error: "no record exists for this id"})
				return
			}
			writeFault(w, err)
			return
		}
		if rec.Status == target {
			writeJSON(w, http.StatusOK, envelope{OK: true, Code: "no_change",
				Record: s.toView(rec)})
			return
		}
		rec.Status = target
		updated, err := s.store.Update(rec)
		if err != nil {
			if errors.Is(err, storage.ErrConflict) {
				writeJSON(w, http.StatusConflict, envelope{
					OK: false, Code: "conflict",
					Error: "current status does not allow this transition"})
				return
			}
			writeFault(w, err)
			return
		}
		code := "confirmed"
		if target == storage.StatusCanceled {
			code = "canceled"
		}
		writeJSON(w, http.StatusOK, envelope{OK: true, Code: code,
			Record: s.toView(updated)})
	}
}

func (s *Server) handleFile(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		rec, err := s.store.Get(id)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				http.NotFound(w, r)
				return
			}
			http.Error(w, "service fault", http.StatusInternalServerError)
			return
		}
		var path string
		switch kind {
		case "raw":
			path = rec.RawPath
		case "clean":
			if rec.CleanPath == "" {
				http.NotFound(w, r)
				return
			}
			path = rec.CleanPath
		}
		if filepath.Dir(path) != filepath.Join(s.store.Dir(), kind) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			http.Error(w, "service fault", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
		if kind == "raw" {
			// Original files are served as attachment text so the browser
			// never executes them inline; the quarantine view uses a
			// sandboxed blob instead.
			w.Header().Set("Content-Disposition", `attachment; filename="original.svg"`)
			w.Header().Set("X-Content-Type-Options", "nosniff")
		}
		_, _ = w.Write(data)
	}
}
