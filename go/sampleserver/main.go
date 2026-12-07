// Command sampleserver is a sample API used by the observer-stage
// integration tests. It hands out observer payloads strictly in
// request order: every request to /observer/next is assigned a
// monotonically increasing sequence number and receives the dataset
// item for that position. POST /reset rewinds the counter so tests
// can be repeated deterministically.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
)

// dataset is fixed so repeated runs serve identical data.
var dataset = []map[string]any{
	{"id": "obs-1", "kind": "resize", "rect": map[string]float64{"top": 0, "left": 0, "width": 120, "height": 80}},
	{"id": "obs-2", "kind": "intersection", "rect": map[string]float64{"top": 40, "left": 0, "width": 200, "height": 160}},
	{"id": "obs-3", "kind": "resize", "rect": map[string]float64{"top": 8, "left": 8, "width": 320, "height": 240}},
}

type sequencer struct {
	mu   sync.Mutex
	next int
}

// take assigns the next sequence number in request-arrival order.
func (s *sequencer) take() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	seq := s.next
	s.next++
	return seq
}

func (s *sequencer) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next = 0
}

type nextResponse struct {
	Seq  int            `json:"seq"`
	Data map[string]any `json:"data"`
}

func main() {
	seq := &sequencer{}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// GET /observer/next serves the dataset item matching this
	// request's position in arrival order.
	mux.HandleFunc("GET /observer/next", func(w http.ResponseWriter, r *http.Request) {
		n := seq.take()
		resp := nextResponse{Seq: n, Data: dataset[n%len(dataset)]}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	// POST /reset rewinds the sequence so a test run can be repeated
	// and observe the exact same data in the exact same order.
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		seq.reset()
		w.WriteHeader(http.StatusNoContent)
	})

	addr := ":8080"
	log.Printf("sampleserver listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
