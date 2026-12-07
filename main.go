package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type operationsResponse struct {
	Scenario string      `json:"scenario"`
	Role     string      `json:"role"`
	Kind     string      `json:"kind"`
	Count    int         `json:"count"`
	Results  []Operation `json:"results"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func operationsFor(scenario string) ([]Operation, bool) {
	switch scenario {
	case "", "default":
		return defaultOperations(), true
	case "empty":
		return []Operation{}, true
	case "stress":
		return stressOperations(), true
	default:
		return nil, false
	}
}

func handleOperations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scenario := q.Get("scenario")
	role := q.Get("role")
	kind := q.Get("kind")

	ops, ok := operationsFor(scenario)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "unknown scenario: " + scenario,
		})
		return
	}

	filtered := make([]Operation, 0, len(ops))
	for _, op := range ops {
		if role != "" && role != "all" && op.Role != role {
			continue
		}
		if kind != "" && kind != "all" && op.Kind != kind {
			continue
		}
		filtered = append(filtered, op)
	}

	// Deterministic small delay so clients can exercise in-flight guard logic.
	time.Sleep(180 * time.Millisecond)

	if scenario == "" {
		scenario = "default"
	}
	writeJSON(w, http.StatusOK, operationsResponse{
		Scenario: scenario,
		Role:     role,
		Kind:     kind,
		Count:    len(filtered),
		Results:  filtered,
	})
}

func handleScenarios(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"scenarios": scenarios,
	})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/scenarios", handleScenarios)
	mux.HandleFunc("GET /api/color-operations", handleOperations)
	mux.Handle("GET /", http.FileServer(http.Dir("web")))

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           loggingMiddleware(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("color fallback previewer listening on %s", strings.TrimPrefix(addr, ":"))
	log.Fatal(server.ListenAndServe())
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Millisecond))
	})
}
