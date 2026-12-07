package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T) (*httptest.Server, *Server) {
	t.Helper()
	srv := NewServer()
	mux := http.NewServeMux()
	srv.Handler(mux)
	return httptest.NewServer(mux), srv
}

func TestFormatSuccess(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	body := `{"region":"US","rawText":"2125550199","caret":10,"source":"type"}`
	resp, err := http.Post(ts.URL+"/api/format", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var got map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got["formatted"] != "+1 212 555 0199" {
		t.Fatalf("formatted = %v", got["formatted"])
	}
	if got["caret"] != float64(15) {
		t.Fatalf("caret round trip = %v", got["caret"])
	}
}

func TestOfflineMode(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/format", strings.NewReader(`{"region":"US","rawText":"12"}`))
	req.Header.Set(modeHeader, ModeOffline)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("offline status = %d", resp.StatusCode)
	}
}

func TestTimeoutModeCanBeCanceled(t *testing.T) {
	ts, _ := newTestServer(t)
	defer ts.Close()

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/format",
		strings.NewReader(`{"region":"US","rawText":"12","source":"paste"}`))
	req.Header.Set(modeHeader, ModeTimeout)

	errCh := make(chan error, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		errCh <- err
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected request to fail after cancellation")
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("canceled request did not return promptly")
	}
}

func TestModeSwitching(t *testing.T) {
	ts, srv := newTestServer(t)
	defer ts.Close()

	for _, m := range []string{ModeOnline, ModeTimeout, ModeOffline} {
		payload, _ := json.Marshal(map[string]string{"mode": m})
		resp, err := http.Post(ts.URL+"/api/mode", "application/json", bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if srv.currentMode() != m {
			t.Fatalf("mode = %q want %q", srv.currentMode(), m)
		}
	}

	resp, err := http.Post(ts.URL+"/api/mode", "application/json", strings.NewReader(`{"mode":"bogus"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid mode status = %d", resp.StatusCode)
	}
}
