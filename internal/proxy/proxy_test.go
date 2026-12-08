package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestProbeReturnsIndependentResponses(t *testing.T) {
	server := New()
	handler := server.NewMux("")

	const n = 64
	ids := make(chan string, n)
	seqs := make(chan uint64, n)
	bodies := make(chan string, n)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			payload := "probe-body-" + strings.Repeat("x", i%5)
			req := httptest.NewRequest(http.MethodPost, "/api/probe", bytes.NewBufferString(payload))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("status = %d, want 200", rec.Code)
				return
			}
			var got probeResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Errorf("decode: %v", err)
				return
			}
			if !got.LocalOnly {
				t.Error("LocalOnly must always be true")
			}
			if got.Echo != payload {
				t.Errorf("echo = %q, want %q", got.Echo, payload)
			}
			ids <- got.RequestID
			seqs <- got.Sequence
			bodies <- got.Echo
		}(i)
	}
	close(start)
	wg.Wait()
	close(ids)
	close(seqs)
	close(bodies)

	seenIDs := map[string]bool{}
	seenSeqs := map[uint64]bool{}
	for id := range ids {
		if id == "" || seenIDs[id] {
			t.Fatalf("request ids must be unique per request, duplicate %q", id)
		}
		seenIDs[id] = true
	}
	for seq := range seqs {
		if seq == 0 || seenSeqs[seq] {
			t.Fatalf("sequence numbers must be unique per request, duplicate %d", seq)
		}
		seenSeqs[seq] = true
	}
	if len(seenIDs) != n || len(seenSeqs) != n {
		t.Fatalf("got %d ids and %d seqs, want %d each", len(seenIDs), len(seenSeqs), n)
	}
}

func TestHealth(t *testing.T) {
	server := New()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	server.NewMux("").ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"localOnly":true`) {
		t.Fatalf("health body = %s", rec.Body.String())
	}
}

func TestNoExternalClientInSource(t *testing.T) {
	// The proxy must remain local-only. Guard against reintroducing an
	// outbound transport/client or a dial to a remote host.
	forbidden := []string{"http.DefaultClient", "http.Get(", "http.Post(", "http.NewRequestWithContext", "DialContext"}
	for _, token := range forbidden {
		if strings.Contains(sourceText(), token) {
			t.Errorf("proxy source must not use %s (no external services allowed)", token)
		}
	}
}

func sourceText() string {
	data, err := os.ReadFile("proxy.go")
	if err != nil {
		return ""
	}
	return string(data)
}
