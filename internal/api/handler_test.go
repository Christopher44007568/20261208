package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"storagebench/internal/api"
	"storagebench/internal/sim"
)

func newTestServer(t *testing.T, webDir string) (*httptest.Server, *sim.Sim) {
	t.Helper()
	s := sim.New()
	s.SetSleeper(func(d time.Duration) { time.Sleep(d) })
	srv := httptest.NewServer(api.New(s, webDir).Handler)
	t.Cleanup(srv.Close)
	return srv, s
}

func postJSON(t *testing.T, client *http.Client, url string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := client.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("post %s: %v", url, err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestHealthAndStateRoundTrip(t *testing.T) {
	srv, _ := newTestServer(t, "")
	resp, err := http.Get(srv.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var health map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health["ok"] != true || health["service"] != "storage-bench-sim" {
		t.Fatalf("bad health: %+v", health)
	}

	status, write := postJSON(t, srv.Client(), srv.URL+"/api/sim/write", map[string]any{
		"idempotencyKey": "h1", "key": "k", "value": map[string]string{"v": "1"},
	})
	if status != 200 || write["ok"] != true {
		t.Fatalf("write status=%d body=%+v", status, write)
	}

	resp2, err := http.Get(srv.URL + "/api/sim/state")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	var state sim.State
	if err := json.NewDecoder(resp2.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if len(state.Items) != 1 || state.Items[0].Key != "k" || len(state.Requests) != 1 {
		t.Fatalf("state mismatch: %+v", state)
	}
}

func TestFaultInjectionQuotaAndClear(t *testing.T) {
	srv, _ := newTestServer(t, "")
	status, cfg := postJSON(t, srv.Client(), srv.URL+"/api/faults", map[string]any{
		"scope": "global", "mode": "quota",
	})
	if status != 200 || cfg["ok"] != true {
		t.Fatalf("configure fault: %d %+v", status, cfg)
	}
	status, write := postJSON(t, srv.Client(), srv.URL+"/api/sim/write", map[string]any{
		"idempotencyKey": "q1", "key": "qk", "value": "x",
	})
	if status != http.StatusInsufficientStorage {
		t.Fatalf("expected 507, got %d", status)
	}
	errBody, _ := write["error"].(map[string]any)
	if errBody["code"] != sim.CodeQuota {
		t.Fatalf("expected QUOTA_EXCEEDED envelope, got %+v", write)
	}

	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/faults", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("clear faults status %d", resp.StatusCode)
	}
	status, write2 := postJSON(t, srv.Client(), srv.URL+"/api/sim/write", map[string]any{
		"idempotencyKey": "q1", "key": "qk", "value": "x",
	})
	if status != 200 || write2["ok"] != true {
		t.Fatalf("retry after clear should succeed: %d %+v", status, write2)
	}
}

func TestTimeoutClientDisconnectStillAppliesAndResendDedupes(t *testing.T) {
	srv, _ := newTestServer(t, "")
	_, _ = postJSON(t, srv.Client(), srv.URL+"/api/faults", map[string]any{
		"scope": "key", "key": "slow-key", "mode": "timeout-once", "delayMs": 250,
	})

	// First attempt: client gives up after 40ms while the server keeps
	// processing and applies the write.
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	body, _ := json.Marshal(map[string]any{
		"idempotencyKey": "slow-idem", "key": "slow-key", "value": "draft",
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/api/sim/write", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	_, err := srv.Client().Do(req)
	if err == nil {
		t.Fatal("expected client timeout/disconnect error")
	}

	// Poll authoritative state: the timed-out write must have landed.
	deadline := time.Now().Add(2 * time.Second)
	var state sim.State
	for time.Now().Before(deadline) {
		resp, gErr := http.Get(srv.URL + "/api/sim/state")
		if gErr == nil {
			_ = json.NewDecoder(resp.Body).Decode(&state)
			resp.Body.Close()
			if len(state.Items) == 1 {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(state.Items) != 1 || state.Items[0].IdempotencyKey != "slow-idem" {
		t.Fatalf("timed-out write should be server-side applied: %+v", state.Items)
	}

	// Resend with the same idempotency key after the fault window: deduped.
	status, resend := postJSON(t, srv.Client(), srv.URL+"/api/sim/write", map[string]any{
		"idempotencyKey": "slow-idem", "key": "slow-key", "value": "draft",
	})
	if status != 200 || resend["replay"] != true {
		t.Fatalf("resend should be replay: %d %+v", status, resend)
	}
	resp, err := http.Get(srv.URL + "/api/sim/state")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_ = json.NewDecoder(resp.Body).Decode(&state)
	if len(state.Items) != 1 {
		t.Fatalf("resend must not duplicate item: %d", len(state.Items))
	}
	var applied, deduped int
	for _, e := range state.Requests {
		if e.Applied {
			applied++
		}
		if e.Outcome == "deduped" {
			deduped++
		}
	}
	if applied != 1 || deduped != 1 || len(state.Requests) < 2 {
		t.Fatalf("expected one applied and one deduped log, got %+v", state.Requests)
	}
}

func TestResetEndpoint(t *testing.T) {
	srv, _ := newTestServer(t, "")
	_, _ = postJSON(t, srv.Client(), srv.URL+"/api/sim/write", map[string]any{
		"idempotencyKey": "r", "key": "rk", "value": 1,
	})
	status, out := postJSON(t, srv.Client(), srv.URL+"/api/experiment/reset", map[string]any{})
	if status != 200 || out["ok"] != true {
		t.Fatalf("reset: %d %+v", status, out)
	}
	resp, err := http.Get(srv.URL + "/api/sim/state")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var state sim.State
	_ = json.NewDecoder(resp.Body).Decode(&state)
	if len(state.Items) != 0 || len(state.Requests) != 0 {
		t.Fatalf("reset did not clear state: %+v", state)
	}
}

func TestStaticWebServingAndCORS(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<title>bench</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, _ := newTestServer(t, dir)

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body := make([]byte, 64)
	n, _ := resp.Body.Read(body)
	if resp.StatusCode != 200 || !strings.Contains(string(body[:n]), "bench") {
		t.Fatalf("index not served: status=%d body=%s", resp.StatusCode, body[:n])
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("CORS header missing: %q", got)
	}

	preflight, err := http.NewRequest(http.MethodOptions, srv.URL+"/api/sim/write", nil)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := http.DefaultClient.Do(preflight)
	if err != nil {
		t.Fatal(err)
	}
	pr.Body.Close()
	if pr.StatusCode != 204 {
		t.Fatalf("preflight status = %d", pr.StatusCode)
	}
}

func TestUnknownFaultModeRejected(t *testing.T) {
	srv, _ := newTestServer(t, "")
	status, out := postJSON(t, srv.Client(), srv.URL+"/api/faults", map[string]any{
		"mode": "nonsense",
	})
	if status != 400 || out["ok"] != false {
		t.Fatalf("expected 400 for unknown mode, got %d %+v", status, out)
	}
}
