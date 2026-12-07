package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"time"
)

// policyVersion is echoed back so the frontend can reject stale confirmations.
const policyVersion = "2026.12-datauri-v1"

type batchRequest struct {
	Items []CheckRequest `json:"items"`
}

type checkResponse struct {
	RequestID   string        `json:"requestId"`
	PolicyVer   string        `json:"policyVersion"`
	StartedAt   time.Time     `json:"startedAt"`
	FinishedAt  time.Time     `json:"finishedAt"`
	DelayMillis int64         `json:"delayMillis"`
	Results     []CheckResult `json:"results"`
}

func newRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "req-unknown"
	}
	return "req-" + hex.EncodeToString(b)
}

// simulateLatency mimics a slow upstream scanner so the UI must handle async races.
func simulateLatency() time.Duration {
	n, err := rand.Int(rand.Reader, big.NewInt(500))
	if err != nil {
		return 400 * time.Millisecond
	}
	return time.Duration(300+n.Int64()) * time.Millisecond
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func handleCheck(w http.ResponseWriter, r *http.Request) {
	var req batchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	started := time.Now()
	delay := simulateLatency()
	time.Sleep(delay)

	results := make([]CheckResult, 0, len(req.Items))
	for _, item := range req.Items {
		results = append(results, checkDataURI(item))
	}
	resp := checkResponse{
		RequestID:   newRequestID(),
		PolicyVer:   policyVersion,
		StartedAt:   started,
		FinishedAt:  time.Now(),
		DelayMillis: delay.Milliseconds(),
		Results:     results,
	}
	w.Header().Set("X-Request-Id", resp.RequestID)
	writeJSON(w, http.StatusOK, resp)
}

// handleRecheck re-validates exactly one resource after a user rewrite.
func handleRecheck(w http.ResponseWriter, r *http.Request) {
	var req CheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	started := time.Now()
	delay := simulateLatency()
	time.Sleep(delay)

	resp := struct {
		RequestID   string      `json:"requestId"`
		PolicyVer   string      `json:"policyVersion"`
		StartedAt   time.Time   `json:"startedAt"`
		FinishedAt  time.Time   `json:"finishedAt"`
		DelayMillis int64       `json:"delayMillis"`
		Result      CheckResult `json:"result"`
	}{
		RequestID:   newRequestID(),
		PolicyVer:   policyVersion,
		StartedAt:   started,
		FinishedAt:  time.Now(),
		DelayMillis: delay.Milliseconds(),
		Result:      checkDataURI(req),
	}
	w.Header().Set("X-Request-Id", resp.RequestID)
	writeJSON(w, http.StatusOK, resp)
}
