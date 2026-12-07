package server

import (
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
)

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, http.StatusNotFound, errors.New("api route not found"), false)
		return
	}

	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" || name == "." {
		name = "index.html"
	}

	file, err := s.web.Open(name)
	if err != nil {
		// SPA fallback: unknown paths render the single page.
		file, err = s.web.Open("index.html")
		if err != nil {
			http.Error(w, "frontend not found", http.StatusInternalServerError)
			return
		}
		name = "index.html"
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil || stat.IsDir() {
		http.Error(w, "frontend not found", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "no-cache")
	seeker, ok := file.(io.ReadSeeker)
	if !ok {
		http.Error(w, "frontend not readable", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, name, stat.ModTime(), seeker)
}
