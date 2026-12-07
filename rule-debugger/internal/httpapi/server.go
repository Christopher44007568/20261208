package httpapi

import (
	"encoding/json"
	"net/http"

	"ruledebugger/internal/engine"
	"ruledebugger/internal/session"
)

// Server wires the debug session manager to the HTTP interface stub.
type Server struct {
	manager *session.Manager
	mux     *http.ServeMux
}

func New(m *session.Manager) *Server {
	s := &Server{manager: m, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

// Mux exposes the router so main can mount embedded static assets.
func (s *Server) Mux() *http.ServeMux {
	return s.mux
}

// envelope is the deterministic response shape. RequestID echoes the
// caller identity so every sample result can be re-checked end to end.
type envelope struct {
	RequestID string   `json:"requestId"`
	OK        bool     `json:"ok"`
	Data      any      `json:"data,omitempty"`
	Error     *errBody `json:"error,omitempty"`
}

type errBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/sample", s.handleSample)
	s.mux.HandleFunc("POST /api/debug/start", s.handleStart)
	s.mux.HandleFunc("POST /api/debug/step", s.handleStep)
	s.mux.HandleFunc("POST /api/debug/resume", s.handleResume)
	s.mux.HandleFunc("POST /api/debug/replay", s.handleReplay)
	s.mux.HandleFunc("POST /api/debug/cancel", s.handleCancel)
	s.mux.HandleFunc("POST /api/debug/breakpoint", s.handleBreakpoint)
	s.mux.HandleFunc("POST /api/version/bump", s.handleBump)
}

func writeJSON(w http.ResponseWriter, status int, body envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeOK(w http.ResponseWriter, r *http.Request, data any) {
	writeJSON(w, http.StatusOK, envelope{
		RequestID: requestID(r),
		OK:        true,
		Data:      data,
	})
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	writeJSON(w, status, envelope{
		RequestID: requestID(r),
		OK:        false,
		Error:     &errBody{Code: code, Message: msg},
	})
}

func decode(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func graphPayload(g *engine.Graph) any {
	return struct {
		Graph      *engine.Graph  `json:"graph"`
		Variables  map[string]any `json:"variables"`
		SampleNote string         `json:"sampleNote"`
	}{
		Graph:      g,
		Variables:  engine.SampleVariables(),
		SampleNote: "样例结果由 Go 接口桩确定性生成，相同请求始终得到相同路径",
	}
}
