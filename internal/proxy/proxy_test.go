package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestModeValidation(t *testing.T) {
	p := New(time.Millisecond, 10*time.Millisecond)
	if err := p.SetMode("bogus"); err == nil {
		t.Fatal("expected error for bogus mode")
	}
	for _, m := range []string{ModeSuccess, ModeOffline, ModeTimeout} {
		if err := p.SetMode(m); err != nil {
			t.Fatalf("SetMode(%q): %v", m, err)
		}
		if got := p.Mode(); got != m {
			t.Fatalf("Mode() = %q, want %q", got, m)
		}
	}
}

func TestSuccessPreservesResponseTime(t *testing.T) {
	p := New(5*time.Millisecond, time.Second)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/upstream/orders", nil)
	p.HandleProxy(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	rt, ok := body["responseTimeMs"].(float64)
	if !ok || rt < 0 {
		t.Fatalf("responseTimeMs missing or invalid: %v", body["responseTimeMs"])
	}
	if hdr := rec.Header().Get("X-Response-Time-Ms"); hdr == "" {
		t.Fatal("X-Response-Time-Ms header missing")
	}
}

func TestOfflineStillRecordsResponseTime(t *testing.T) {
	p := New(time.Millisecond, time.Second)
	if err := p.SetMode(ModeOffline); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/upstream/orders", nil)
	p.HandleProxy(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	m := p.Metrics()
	counts := m["countsByMode"].(map[string]int)
	if counts[ModeOffline] != 1 {
		t.Fatalf("offline count = %d, want 1", counts[ModeOffline])
	}
	hist := m["history"].([]CallRecord)
	if hist[0].ResponseTimeMs < 0 {
		t.Fatal("offline call must still carry response time")
	}
}

func TestTimeoutReportedAndCounted(t *testing.T) {
	p := New(time.Millisecond, 8*time.Millisecond)
	if err := p.SetMode(ModeTimeout); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/upstream/orders", nil)
	p.HandleProxy(rec, req)

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504", rec.Code)
	}
	m := p.Metrics()
	if m["timeouts"].(int) != 1 {
		t.Fatalf("timeouts = %v, want 1", m["timeouts"])
	}
	hist := m["history"].([]CallRecord)
	if !hist[0].TimedOut {
		t.Fatal("record should be flagged timed out")
	}
}

func TestModeEndpoint(t *testing.T) {
	p := New(time.Millisecond, time.Second)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/mode",
		jsonReader(map[string]string{"mode": ModeOffline}))
	p.HandleMode(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if p.Mode() != ModeOffline {
		t.Fatalf("mode = %q, want offline", p.Mode())
	}

	bad := httptest.NewRecorder()
	badReq := httptest.NewRequest(http.MethodPost, "/api/proxy/mode",
		jsonReader(map[string]string{"mode": "nope"}))
	p.HandleMode(bad, badReq)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad mode status = %d, want 400", bad.Code)
	}
}
