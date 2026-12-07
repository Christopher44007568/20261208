package api

import (
	"net/http"

	"routeconstraint/internal/graph"
	"routeconstraint/internal/store"
)

// Server 聚合存储与静态资源目录，提供全部 HTTP 接口。
type Server struct {
	Store     *store.Store
	StaticDir string
}

// New 构造 API 服务器。
func New(st *store.Store, staticDir string) *Server {
	return &Server{Store: st, StaticDir: staticDir}
}

// Handler 注册全部路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/graph", s.handleGraph)
	mux.HandleFunc("POST /api/search", s.handleSearch)
	mux.HandleFunc("POST /api/waypoints/{id}/close", s.handleClose)
	mux.HandleFunc("POST /api/waypoints/{id}/restore", s.handleRestore)
	mux.HandleFunc("POST /api/waypoints/{id}/fold", s.handleFold)
	mux.HandleFunc("POST /api/failures/diagnose", s.handleDiagnose)
	mux.HandleFunc("GET /api/failures/{id}/verify", s.handleVerify)
	mux.HandleFunc("GET /api/drafts/{objectId}", s.handleGetDraft)
	mux.HandleFunc("PUT /api/drafts/{objectId}", s.handlePutDraft)
	mux.HandleFunc("GET /api/drafts", s.handleListDrafts)
	mux.Handle("GET /", http.FileServer(http.Dir(s.StaticDir)))
	return logging(mux)
}

type graphSnapshot struct {
	Nodes   []graph.Node `json:"nodes"`
	Edges   []graph.Edge `json:"edges"`
	Version int64        `json:"version"`
	Hash    string       `json:"hash"`
	Closed  []string     `json:"closed"`
}

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	st := s.Store
	g := st.Graph()
	nodes := make([]graph.Node, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		nodes = append(nodes, *n)
	}
	edges := make([]graph.Edge, 0, len(g.Edges))
	for _, e := range g.Edges {
		edges = append(edges, *e)
	}
	writeJSON(w, http.StatusOK, graphSnapshot{
		Nodes: nodes, Edges: edges,
		Version: st.Version(), Hash: st.GraphHash(), Closed: st.ClosedIDs(),
	})
}

type searchEnvelope struct {
	Response graph.SearchResponse `json:"response"`
	Cached   bool                 `json:"cached"`
	Version  int64                `json:"version"`
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	var req graph.SearchRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Origin == "" || req.Destination == "" {
		writeError(w, http.StatusBadRequest, "origin and destination are required")
		return
	}
	resp, cached, version := s.Store.Search(req)
	writeJSON(w, http.StatusOK, searchEnvelope{
		Response: resp, Cached: cached, Version: version,
	})
}

func (s *Server) handleClose(w http.ResponseWriter, r *http.Request) {
	if !s.Store.CloseWaypoint(r.PathValue("id")) {
		writeError(w, http.StatusConflict, "waypoint already closed or unknown")
		return
	}
	s.writeMutation(w)
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	if !s.Store.RestoreWaypoint(r.PathValue("id")) {
		writeError(w, http.StatusConflict, "waypoint not closed or unknown")
		return
	}
	s.writeMutation(w)
}

type foldBody struct {
	Folded bool `json:"folded"`
}

func (s *Server) handleFold(w http.ResponseWriter, r *http.Request) {
	var body foldBody
	if !decode(w, r, &body) {
		return
	}
	if !s.Store.SetFolded(r.PathValue("id"), body.Folded) {
		writeError(w, http.StatusNotFound, "unknown waypoint")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.Store.Version(), "hash": s.Store.GraphHash(),
		"note": "fold is view-only and does not change graph semantics",
	})
}

func (s *Server) writeMutation(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.Store.Version(), "hash": s.Store.GraphHash(),
		"closed": s.Store.ClosedIDs(),
	})
}
