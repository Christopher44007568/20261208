package mockapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDownloadEndpointFailureThenSuccess(t *testing.T) {
	srv := NewServer()
	srv.Store.SetScenario("logo.png", Scenario{FailTimes: 1, Status: 503})
	handler := srv.Handler()

	req := httptest.NewRequest(http.MethodGet,
		"/download/logo.png?session=s1", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("first call status=%d want 503", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet,
		"/download/logo.png?session=s1", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("second call status=%d want 200", rec.Code)
	}

	// A second session independently replays the failure.
	req = httptest.NewRequest(http.MethodGet,
		"/download/logo.png?session=s2", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("isolated session status=%d want 503", rec.Code)
	}
}

func TestDownloadRequiresSession(t *testing.T) {
	srv := NewServer()
	req := httptest.NewRequest(http.MethodGet, "/download/logo.png", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400", rec.Code)
	}
}

func TestScenarioRegistrationAndStats(t *testing.T) {
	srv := NewServer()
	handler := srv.Handler()

	body := `{"key":"page.html","failTimes":2,"status":500}`
	req := httptest.NewRequest(http.MethodPost, "/api/scenarios",
		strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("scenario status=%d want 200", rec.Code)
	}

	_, _, _ = srv.Store.Acquire("sess-x", "page.html")
	stats := srv.Store.Stats("sess-x")
	if len(stats.Keys) != 1 || stats.Keys[0].Remaining != 1 {
		raw, _ := json.Marshal(stats)
		t.Fatalf("unexpected stats: %s", raw)
	}
}
