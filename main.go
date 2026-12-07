package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"reltime/internal/reltime"
)

//go:embed web
var webAssets embed.FS

type metaResponse struct {
	Contract      string   `json:"contract"`
	EngineVersion string   `json:"engineVersion"`
	Timezone      string   `json:"timezone"`
	Locales       []string `json:"locales"`
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "engine": "go"})
	})
	mux.HandleFunc("GET /api/meta", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, metaResponse{
			Contract: reltime.Contract, EngineVersion: reltime.EngineVersion,
			Timezone: reltime.DefaultTZ, Locales: reltime.Locales(),
		})
	})
	mux.HandleFunc("POST /api/evaluate", handleEvaluate)
	mux.HandleFunc("GET /api/simulate", func(w http.ResponseWriter, r *http.Request) {
		reference := r.URL.Query().Get("reference")
		if reference == "" {
			reference = "2026-12-08T12:00:00+08:00"
		}
		report, err := reltime.Simulate(reference, reltime.DefaultTZ)
		if err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_REFERENCE", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, report)
	})

	assets, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", noCache(http.FileServer(http.FS(assets))))
	mux.Handle("GET /assets/", noCache(http.FileServer(http.FS(assets))))

	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("reltime editor listening on http://localhost:%s", port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func handleEvaluate(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var request reltime.EvaluateRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	response, err := reltime.Evaluate(request.ReferenceTime, request.TargetTime, request.Timezone, request.Locales)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_TIME", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("encode response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".html") || r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Microsecond))
		}
	})
}
