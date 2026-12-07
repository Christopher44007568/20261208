package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"hieragg/internal/agg"
)

type Server struct {
	ds  *agg.DataSet
	mux *http.ServeMux
}

func New(staticDir string) *Server {
	ds := agg.Generate()
	s := &Server{ds: ds, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /api/schema", s.schema)
	s.mux.HandleFunc("GET /api/facts", s.facts)
	s.mux.HandleFunc("POST /api/query", s.query)
	s.mux.HandleFunc("POST /api/delta", s.delta)
	if staticDir != "" {
		s.mux.Handle("/", http.FileServer(http.Dir(staticDir)))
	}
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any, status int) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("encode: %v", err)
	}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, map[string]string{"error": msg}, status)
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (s *Server) schema(w http.ResponseWriter, r *http.Request) {
	type schema struct {
		Rows     []agg.Member      `json:"rows"`
		Cols     []agg.Member      `json:"cols"`
		Measures []string          `json:"measures"`
		Methods  []string          `json:"methods"`
		Statuses map[string]string `json:"statuses"`
	}
	writeJSON(w, schema{
		Rows:     s.ds.Rows,
		Cols:     s.ds.Cols,
		Measures: s.ds.Measures,
		Methods: []string{
			agg.MethodCount, agg.MethodSum, agg.MethodAvg,
			agg.MethodMin, agg.MethodMax, agg.MethodUnique,
		},
		Statuses: map[string]string{
			agg.StatusValue:   "已计算",
			agg.StatusZero:    "真实零值",
			agg.StatusEmpty:   "无样本区间",
			agg.StatusMissing: "样本数值全缺失",
			agg.StatusGap:     "依赖缺口（占位，非最终答案）",
		},
	}, http.StatusOK)
}

func (s *Server) facts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"facts": s.ds.Facts,
		"count": len(s.ds.Facts),
	}, http.StatusOK)
}

func (s *Server) query(w http.ResponseWriter, r *http.Request) {
	var cfg agg.QueryConfig
	if err := decode(r, &cfg); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	normalize(&cfg)
	if err := validate(s.ds, cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, agg.Compute(s.ds, cfg), http.StatusOK)
}

func (s *Server) delta(w http.ResponseWriter, r *http.Request) {
	var req agg.DeltaRequest
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体解析失败: "+err.Error())
		return
	}
	normalize(&req.Current)
	normalize(&req.Previous)
	if err := validate(s.ds, req.Current); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, agg.BuildDelta(s.ds, req), http.StatusOK)
}

func normalize(cfg *agg.QueryConfig) {
	if cfg.Measure == "" {
		cfg.Measure = "amount"
	}
	if cfg.LeafMethod == "" {
		cfg.LeafMethod = agg.MethodSum
	}
	if cfg.RowMethod == "" {
		cfg.RowMethod = agg.MethodSum
	}
	if cfg.ColMethod == "" {
		cfg.ColMethod = agg.MethodSum
	}
	if cfg.HiddenRows == nil {
		cfg.HiddenRows = [][]string{}
	}
	if cfg.HiddenCols == nil {
		cfg.HiddenCols = [][]string{}
	}
}

func validate(ds *agg.DataSet, cfg agg.QueryConfig) error {
	okMeasure := false
	for _, m := range ds.Measures {
		if m == cfg.Measure {
			okMeasure = true
		}
	}
	if !okMeasure {
		return fmt.Errorf("未知指标: %s", cfg.Measure)
	}
	methods := map[string]bool{
		agg.MethodCount: true, agg.MethodSum: true, agg.MethodAvg: true,
		agg.MethodMin: true, agg.MethodMax: true, agg.MethodUnique: true,
	}
	for _, m := range []string{cfg.LeafMethod, cfg.RowMethod, cfg.ColMethod} {
		if !methods[m] {
			return fmt.Errorf("未知聚合口径: %s", m)
		}
	}
	if cfg.Measure == "quantity" &&
		(cfg.LeafMethod == agg.MethodUnique || cfg.RowMethod == agg.MethodUnique ||
			cfg.ColMethod == agg.MethodUnique) {
		return fmt.Errorf("唯一值口径仅适用于 amount 指标（按负责人去重）")
	}
	return nil
}
