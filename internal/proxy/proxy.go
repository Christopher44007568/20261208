// Package proxy implements the local Go request proxy that serves the facet
// result explorer. It is local-only: every renderable mock payload is produced
// in-process from the deterministic facet snapshot and no outbound HTTP client
// is constructed. Upstream-style failures are simulated with explicit fault
// injection and always returned as structured, human-readable reasons.
package proxy

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"time"

	"facetexplorer/internal/facet"
)

// Proxy is the request proxy. It holds the immutable mock snapshot and only
// aggregate counters; requests never share mutable response state.
type Proxy struct {
	snapshot *facet.Snapshot
	sequence atomic.Uint64
}

// New builds a proxy backed by the default mock snapshot.
func New() *Proxy {
	return &Proxy{snapshot: facet.DefaultSnapshot()}
}

// Snapshot exposes the backed snapshot (used by tests and /api/snapshot).
func (p *Proxy) Snapshot() *facet.Snapshot { return p.snapshot }

// LocalOnly is a design constant asserted by tests.
func (p *Proxy) LocalOnly() bool { return true }

// NewMux wires API routes and, when staticDir is non-empty, serves the
// explorer web client from the same origin.
func (p *Proxy) NewMux(staticDir string) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", p.handleHealth)
	mux.HandleFunc("/api/explore", p.handleExplore)
	mux.HandleFunc("/api/payload", p.handleExplore)
	mux.HandleFunc("/api/snapshot", p.handleSnapshot)
	if staticDir != "" {
		mux.Handle("/", http.FileServer(http.Dir(staticDir)))
	}
	return mux
}

func (p *Proxy) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "localOnly": true, "service": "facet-result-proxy",
		"snapshotId": p.snapshot.ID, "digest": p.snapshot.Digest,
	})
}

func (p *Proxy) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	if id := r.URL.Query().Get("snapshot"); id != "" && id != p.snapshot.ID {
		writeError(w, http.StatusNotFound, errorDetail{
			Code:   "unknown_snapshot",
			Reason: "未知快照「" + id + "」；本代理仅下发快照「" + p.snapshot.ID + "」（digest " + p.snapshot.Digest + "）。",
			Source: "facet-proxy", Retryable: false,
		}, p.meta())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "requestMeta": p.meta(), "snapshot": p.snapshot,
	})
}

// requestMeta is per-request correlation metadata.
type requestMeta struct {
	RequestID      string `json:"requestId"`
	Sequence       uint64 `json:"sequence"`
	GeneratedAtUTC string `json:"generatedAtUtc"`
	Proxy          string `json:"proxy"`
}

func (p *Proxy) meta() requestMeta {
	return requestMeta{
		RequestID:      newRequestID(),
		Sequence:       p.sequence.Add(1),
		GeneratedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
		Proxy:          "facet-result-proxy",
	}
}

// envelope embeds the directly-renderable facet payload and promotes its
// fields to the top level of the JSON response.
type envelope struct {
	*facet.Payload
	requestMeta
}

type errorDetail struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Reason    string         `json:"reason"`
	Source    string         `json:"source"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details,omitempty"`
}

type errorEnvelope struct {
	OK    bool        `json:"ok"`
	Error errorDetail `json:"error"`
	requestMeta
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, detail errorDetail, meta requestMeta) {
	if detail.Source == "" {
		detail.Source = "facet-proxy"
	}
	if detail.Message == "" {
		detail.Message = detail.Reason
	}
	writeJSON(w, status, errorEnvelope{OK: false, Error: detail, requestMeta: meta})
}

func newRequestID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(raw[:])
}
