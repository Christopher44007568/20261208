package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path"
	"strings"
)

// webRoot is overridable in tests; it points at the vanilla-JS frontend.
var webRoot = "web"

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/") {
		http.NotFound(w, r)
		return
	}
	clean := path.Clean(r.URL.Path)
	if clean == "/" {
		clean = "/index.html"
	}
	file := webRoot + clean
	if _, err := os.Stat(file); err != nil {
		http.NotFound(w, r)
		return
	}
	http.FileServer(http.Dir(webRoot)).ServeHTTP(w, r)
}

func jsonEncode(w http.ResponseWriter, payload any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	return json.NewEncoder(w).Encode(payload)
}
