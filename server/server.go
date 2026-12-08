package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	defaultTimeoutDelayMS = 1500
	defaultNormalDelayMS  = 180
)

// Config configures a mock server.
type Config struct {
	WebFS          fs.FS
	TimeoutDelayMS int
	NormalDelayMS  int
}

// NewHandler builds the mock HTTP handler.
func NewHandler(cfg Config) (http.Handler, *Service) {
	timeout := cfg.TimeoutDelayMS
	if timeout <= 0 {
		timeout = defaultTimeoutDelayMS
	}
	normal := cfg.NormalDelayMS
	if normal <= 0 {
		normal = defaultNormalDelayMS
	}
	svc := NewService(timeout, normal)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", handleHealth)
	mux.HandleFunc("GET /api/async", svc.handleAsync)
	mux.HandleFunc("GET /api/font", svc.handleFont)
	mux.HandleFunc("GET /api/image", svc.handleImage)
	mux.HandleFunc("POST /api/replay", svc.handleReplay)
	mux.HandleFunc("POST /api/reset", svc.handleReset)
	mux.HandleFunc("GET /api/logs", svc.handleLogs)
	mux.HandleFunc("GET /api/status", svc.handleStatus)

	if cfg.WebFS != nil {
		fileServer := http.FileServer(http.FS(cfg.WebFS))
		mux.Handle("GET /", fileServer)
	}

	return mux, svc
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func sessionFrom(r *http.Request) string {
	session := r.URL.Query().Get("session")
	if session == "" {
		session = "default"
	}
	return session
}

func (s *Service) handleAsync(w http.ResponseWriter, r *http.Request) {
	session := sessionFrom(r)
	plan := s.NextCall(session, "/api/async")

	select {
	case <-time.After(plan.Delay):
	case <-r.Context().Done():
		// Client gave up first; the call log already records the timeout.
		return
	}

	if plan.TimedOut {
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{
			"error":   "simulated one-shot timeout",
			"session": session,
			"retry":   "the next call will succeed",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"kind":    "async-block",
		"session": session,
		"items": []map[string]string{
			{"title": "异步推荐位", "body": "由 /api/async 返回，插入后会推动下方内容下移。"},
			{"title": "延迟加载卡片", "body": "正常请求很快返回，用于对比超时重放差异。"},
		},
	})
}

func (s *Service) handleFont(w http.ResponseWriter, r *http.Request) {
	session := sessionFrom(r)
	plan := s.NextCall(session, "/api/font")

	select {
	case <-time.After(plan.Delay):
	case <-r.Context().Done():
		return
	}
	if plan.TimedOut {
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{
			"error":    "simulated one-shot timeout",
			"session":  session,
			"endpoint": "/api/font",
		})
		return
	}

	fontName := r.URL.Query().Get("name")
	if fontName == "" {
		fontName = "DejaVuSans"
	}
	w.Header().Set("Content-Type", "font/ttf")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Mock-Font", fontName)
	w.Header().Set("X-Mock-Delay-Ms", strconv.Itoa(int(plan.Delay/time.Millisecond)))
	_, _ = w.Write(embeddedFont())
}

func (s *Service) handleImage(w http.ResponseWriter, r *http.Request) {
	session := sessionFrom(r)
	plan := s.NextCall(session, "/api/image")

	select {
	case <-time.After(plan.Delay):
	case <-r.Context().Done():
		return
	}
	if plan.TimedOut {
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{
			"error":    "simulated one-shot timeout",
			"session":  session,
			"endpoint": "/api/image",
		})
		return
	}

	width := atoiDefault(r.URL.Query().Get("w"), 320)
	height := atoiDefault(r.URL.Query().Get("h"), 180)
	label := r.URL.Query().Get("label")
	if label == "" {
		label = "mock-image"
	}

	svg := fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d">`+
			`<rect width="100%%" height="100%%" fill="#c7d2fe"/>`+
			`<text x="50%%" y="50%%" dominant-baseline="middle" text-anchor="middle" `+
			`font-family="sans-serif" font-size="20" fill="#1e3a8a">%s %dx%d</text></svg>`,
		width, height, strings.ReplaceAll(label, `<`, ""), width, height,
	)
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Mock-Delay-Ms", strconv.Itoa(int(plan.Delay/time.Millisecond)))
	_, _ = w.Write([]byte(svg))
}

func atoiDefault(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func (s *Service) handleReplay(w http.ResponseWriter, r *http.Request) {
	session := sessionFrom(r)
	status := s.Replay(session)
	writeJSON(w, http.StatusOK, map[string]any{
		"replayed": true,
		"status":   status,
	})
}

func (s *Service) handleReset(w http.ResponseWriter, _ *http.Request) {
	s.Reset()
	writeJSON(w, http.StatusOK, map[string]bool{"reset": true})
}

func (s *Service) handleLogs(w http.ResponseWriter, r *http.Request) {
	logs := s.Logs()
	if filter := r.URL.Query().Get("session"); filter != "" {
		filtered := make([]CallLog, 0, len(logs))
		for _, entry := range logs {
			if entry.Session == filter {
				filtered = append(filtered, entry)
			}
		}
		logs = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Service) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Status(sessionFrom(r)))
}
