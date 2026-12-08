package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"time"
)

// faultRule describes injected latency and/or failure for a business key.
type faultRule struct {
	Status  int           `json:"status"`
	Delay   time.Duration `json:"-"`
	DelayMS int64         `json:"delayMs"`
}

type simulator struct {
	faults map[string]faultRule
}

func newSimulator() *simulator {
	return &simulator{faults: map[string]faultRule{}}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *simulator) ruleFor(bizKey string) (faultRule, bool) {
	if rule, ok := s.faults[bizKey]; ok {
		return rule, true
	}
	rule, ok := s.faults["*"]
	return rule, ok
}

// handleRecord serves GET /api/records?bizKey=...
func (s *simulator) handleRecord(w http.ResponseWriter, r *http.Request) {
	bizKey := r.URL.Query().Get("bizKey")
	if bizKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "missing required query parameter bizKey",
		})
		return
	}

	rule, hasFault := s.ruleFor(bizKey)
	if hasFault && rule.Delay > 0 {
		select {
		case <-time.After(rule.Delay):
		case <-r.Context().Done():
			return
		}
	}
	if hasFault && rule.Status >= 400 {
		writeJSON(w, rule.Status, map[string]string{
			"error":  "injected fault",
			"bizKey": bizKey,
		})
		return
	}

	rec, err := lookupRecord(bizKey)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *simulator) handleFaults(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			BizKey  string `json:"bizKey"`
			Status  int    `json:"status"`
			DelayMS int64  `json:"delayMs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if req.BizKey == "" {
			req.BizKey = "*"
		}
		s.faults[req.BizKey] = faultRule{
			Status:  req.Status,
			Delay:   time.Duration(req.DelayMS) * time.Millisecond,
			DelayMS: req.DelayMS,
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "applied", "bizKey": req.BizKey})
	case http.MethodDelete:
		bizKey := r.URL.Query().Get("bizKey")
		if bizKey == "" {
			s.faults = map[string]faultRule{}
		} else {
			delete(s.faults, bizKey)
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

func (s *simulator) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "degradation-loader-simulator"})
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	webDir := flag.String("web", "../web", "directory of static web assets")
	flag.Parse()

	sim := newSimulator()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", sim.handleHealth)
	mux.HandleFunc("GET /api/records", sim.handleRecord)
	mux.HandleFunc("/api/faults", sim.handleFaults)
	mux.Handle("/", http.FileServer(http.Dir(*webDir)))

	log.Printf("simulator listening on %s (web dir: %s)", *addr, *webDir)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
