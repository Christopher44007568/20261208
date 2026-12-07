package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	seq := &sequencer{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /observer/next", func(w http.ResponseWriter, r *http.Request) {
		n := seq.take()
		resp := nextResponse{Seq: n, Data: dataset[n%len(dataset)]}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("POST /reset", func(w http.ResponseWriter, r *http.Request) {
		seq.reset()
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func fetchNext(t *testing.T, base string) nextResponse {
	t.Helper()
	resp, err := http.Get(base + "/observer/next")
	if err != nil {
		t.Fatalf("GET /observer/next: %v", err)
	}
	defer resp.Body.Close()
	var out nextResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

func TestServesDataInRequestOrder(t *testing.T) {
	srv := newTestServer(t)
	for i := 0; i < 5; i++ {
		got := fetchNext(t, srv.URL)
		if got.Seq != i {
			t.Fatalf("request %d: got seq %d", i, got.Seq)
		}
		wantID := dataset[i%len(dataset)]["id"]
		if got.Data["id"] != wantID {
			t.Fatalf("request %d: got id %v, want %v", i, got.Data["id"], wantID)
		}
	}
}

func TestResetMakesRunsRepeatable(t *testing.T) {
	srv := newTestServer(t)
	first := fetchNext(t, srv.URL)
	resp, err := http.Post(srv.URL+"/reset", "", nil)
	if err != nil {
		t.Fatalf("POST /reset: %v", err)
	}
	resp.Body.Close()
	second := fetchNext(t, srv.URL)
	if first.Seq != second.Seq || first.Data["id"] != second.Data["id"] {
		t.Fatalf("after reset got %+v, want %+v", second, first)
	}
}

func TestConcurrentRequestsGetUniqueOrderedSeqs(t *testing.T) {
	srv := newTestServer(t)
	const n = 20
	seen := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Get(srv.URL + "/observer/next")
			if err != nil {
				t.Error(fmt.Errorf("GET: %w", err))
				return
			}
			defer resp.Body.Close()
			var out nextResponse
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				t.Error(fmt.Errorf("decode: %w", err))
				return
			}
			if out.Seq >= 0 && out.Seq < n {
				seen[out.Seq]++
			}
		}()
	}
	wg.Wait()
	for seq, count := range seen {
		if count != 1 {
			t.Fatalf("seq %d served %d times, want exactly 1", seq, count)
		}
	}
}
