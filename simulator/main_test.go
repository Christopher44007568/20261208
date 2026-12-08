package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestServer() (*simulator, http.Handler) {
	sim := newSimulator()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/records", sim.handleRecord)
	mux.HandleFunc("/api/faults", sim.handleFaults)
	mux.HandleFunc("GET /api/health", sim.handleHealth)
	return sim, mux
}

func decodeBody(t *testing.T, res *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, res.Body.String())
	}
	return body
}

func TestRecordByBusinessKey(t *testing.T) {
	_, mux := newTestServer()

	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/records?bizKey=cust-1001", nil)
	mux.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.Code)
	}
	body := decodeBody(t, res)
	if body["bizKey"] != "cust-1001" {
		t.Fatalf("bizKey = %v, want cust-1001", body["bizKey"])
	}
	if body["name"] == "" {
		t.Fatal("expected seeded name in record")
	}
}

func TestRecordMissingParam(t *testing.T) {
	_, mux := newTestServer()
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/records", nil))
	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", res.Code)
	}
}

func TestRecordUnknownKey(t *testing.T) {
	_, mux := newTestServer()
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/records?bizKey=missing-9", nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", res.Code)
	}
}

func TestInjectedFault(t *testing.T) {
	sim, mux := newTestServer()
	sim.faults["cust-1002"] = faultRule{Status: http.StatusServiceUnavailable, Delay: 10 * time.Millisecond}

	start := time.Now()
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/records?bizKey=cust-1002", nil))

	if res.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", res.Code)
	}
	if time.Since(start) < 10*time.Millisecond {
		t.Fatal("expected injected delay to elapse")
	}
	body := decodeBody(t, res)
	if body["bizKey"] != "cust-1002" {
		t.Fatalf("fault body bizKey = %v", body["bizKey"])
	}
}

func TestWildcardFaultAndClear(t *testing.T) {
	_, mux := newTestServer()

	faultRes := httptest.NewRecorder()
	mux.ServeHTTP(faultRes, httptest.NewRequest(http.MethodPost, "/api/faults",
		strings.NewReader(`{"bizKey":"*","status":500}`)))
	if faultRes.Code != http.StatusOK {
		t.Fatalf("fault post status = %d", faultRes.Code)
	}

	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/records?bizKey=order-2001", nil))
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 via wildcard", res.Code)
	}

	clearRes := httptest.NewRecorder()
	mux.ServeHTTP(clearRes, httptest.NewRequest(http.MethodDelete, "/api/faults", nil))
	if clearRes.Code != http.StatusOK {
		t.Fatalf("clear status = %d", clearRes.Code)
	}

	res2 := httptest.NewRecorder()
	mux.ServeHTTP(res2, httptest.NewRequest(http.MethodGet, "/api/records?bizKey=order-2001", nil))
	if res2.Code != http.StatusOK {
		t.Fatalf("status after clear = %d, want 200", res2.Code)
	}
}

func TestHealth(t *testing.T) {
	_, mux := newTestServer()
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("health status = %d", res.Code)
	}
}
