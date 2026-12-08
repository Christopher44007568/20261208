// Package proxy implements the request proxy for the container-query
// fallback lab. It can switch the upstream interface between success,
// offline and timeout modes while always recording response time.
package proxy

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ModeSuccess = "success"
	ModeOffline = "offline"
	ModeTimeout = "timeout"
)

// CallRecord is one proxied call. ResponseTimeMs is always populated,
// including for offline failures and timeouts.
type CallRecord struct {
	At             time.Time `json:"at"`
	Mode           string    `json:"mode"`
	Method         string    `json:"method"`
	Path           string    `json:"path"`
	Status         int       `json:"status"`
	ResponseTimeMs int64     `json:"responseTimeMs"`
	TimedOut       bool      `json:"timedOut"`
}

type Proxy struct {
	mu sync.RWMutex

	mode           string
	successLatency time.Duration
	timeoutAfter   time.Duration

	records []CallRecord
	maxHist int
}

func New(successLatency, timeoutAfter time.Duration) *Proxy {
	return &Proxy{
		mode:           ModeSuccess,
		successLatency: successLatency,
		timeoutAfter:   timeoutAfter,
		maxHist:        50,
	}
}

func (p *Proxy) Mode() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.mode
}

// SetMode validates and switches the proxy mode.
func (p *Proxy) SetMode(mode string) error {
	switch mode {
	case ModeSuccess, ModeOffline, ModeTimeout:
	default:
		return &ModeError{mode}
	}
	p.mu.Lock()
	p.mode = mode
	p.mu.Unlock()
	return nil
}

type ModeError struct{ Mode string }

func (e *ModeError) Error() string {
	return "proxy: unsupported mode " + e.Mode
}

func (p *Proxy) HandleMode(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]string{"mode": p.Mode()})
	case http.MethodPost:
		var body struct {
			Mode string `json:"mode"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
			return
		}
		if err := p.SetMode(strings.TrimSpace(body.Mode)); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"mode": p.Mode()})
	default:
	w.Header().Set("Allow", "GET, POST")
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}

// HandleProxy is the catch-all proxied interface.
func (p *Proxy) HandleProxy(w http.ResponseWriter, r *http.Request) {
	mode := p.Mode()
	start := time.Now()

	switch mode {
	case ModeOffline:
		elapsed := time.Since(start)
		p.record(CallRecord{
			At: time.Now(), Mode: mode, Method: r.Method, Path: r.URL.Path,
			Status: http.StatusServiceUnavailable, ResponseTimeMs: elapsed.Milliseconds(),
		})
		w.Header().Set("X-Proxy-Mode", mode)
		w.Header().Set("X-Response-Time-Ms", strMS(elapsed))
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error":          "upstream offline",
			"mode":           mode,
			"responseTimeMs": elapsed.Milliseconds(),
		})
	return

	case ModeTimeout:
		timer := time.NewTimer(p.timeoutAfter)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
			// Client gave up; still record the elapsed time.
			elapsed := time.Since(start)
			p.record(CallRecord{
				At: time.Now(), Mode: mode, Method: r.Method, Path: r.URL.Path,
				Status: 499, ResponseTimeMs: elapsed.Milliseconds(), TimedOut: true,
			})
			return
		case <-timer.C:
		}
		elapsed := time.Since(start)
		p.record(CallRecord{
			At: time.Now(), Mode: mode, Method: r.Method, Path: r.URL.Path,
			Status: http.StatusGatewayTimeout, ResponseTimeMs: elapsed.Milliseconds(), TimedOut: true,
		})
		w.Header().Set("X-Proxy-Mode", mode)
		w.Header().Set("X-Response-Time-Ms", strMS(elapsed))
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{
			"error":          "upstream timeout",
			"mode":           mode,
			"responseTimeMs": elapsed.Milliseconds(),
		})
	return
	}

	// success: simulate a real upstream taking some response time.
	timer := time.NewTimer(p.successLatency)
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		elapsed := time.Since(start)
		p.record(CallRecord{
			At: time.Now(), Mode: mode, Method: r.Method, Path: r.URL.Path,
			Status: 499, ResponseTimeMs: elapsed.Milliseconds(),
		})
		return
	case <-timer.C:
	}
	elapsed := time.Since(start)
	p.record(CallRecord{
		At: time.Now(), Mode: mode, Method: r.Method, Path: r.URL.Path,
		Status: http.StatusOK, ResponseTimeMs: elapsed.Milliseconds(),
})
	w.Header().Set("X-Proxy-Mode", mode)
	w.Header().Set("X-Response-Time-Ms", strMS(elapsed))
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":           mode,
		"method":         r.Method,
		"path":           r.URL.Path,
		"payload":        "ok",
		"responseTimeMs": elapsed.Milliseconds(),
	})
}

func (p *Proxy) record(rec CallRecord) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.records = append(p.records, rec)
	if len(p.records) > p.maxHist {
		p.records = p.records[len(p.records)-p.maxHist:]
	}
}

// Metrics summarizes calls, preserving response-time statistics per mode.
func (p *Proxy) Metrics() map[string]any {
	p.mu.RLock()
	defer p.mu.RUnlock()

	counts := map[string]int{}
	totalMS := map[string]int64{}
	timeouts := 0
	for _, rec := range p.records {
		counts[rec.Mode]++
		totalMS[rec.Mode] += rec.ResponseTimeMs
		if rec.TimedOut {
			timeouts++
		}
	}
	avg := map[string]int64{}
	for mode, n := range counts {
		avg[mode] = totalMS[mode] / int64(n)
	}
	hist := make([]CallRecord, len(p.records))
	copy(hist, p.records)
	return map[string]any{
		"mode":              p.mode,
		"total":             len(p.records),
		"countsByMode":      counts,
		"avgResponseTimeMs": avg,
		"timeouts":          timeouts,
		"history":           hist,
	}
}

func (p *Proxy) HandleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, p.Metrics())
}

func strMS(d time.Duration) string {
	return strconv.FormatInt(d.Milliseconds(), 10)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
