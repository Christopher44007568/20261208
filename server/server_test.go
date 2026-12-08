package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	webFS := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html>")},
	}
	handler, _ := NewHandler(Config{WebFS: webFS, TimeoutDelayMS: 10, NormalDelayMS: 1})
	return handler
}

func TestAsyncEndpointTimesOutOnceThenRecovers(t *testing.T) {
	handler := newTestHandler(t)
	server := httptest.NewServer(handler)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/async?session=run-1")
	if err != nil {
		t.Fatalf("first request failed: %v", err)
	}
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("first request expected 504, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	resp2, err := http.Get(server.URL + "/api/async?session=run-1")
	if err != nil {
		t.Fatalf("second request failed: %v", err)
	}
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("second request expected 200, got %d", resp2.StatusCode)
	}
	body, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if payload["kind"] != "async-block" {
		t.Fatalf("unexpected payload kind: %v", payload["kind"])
	}
}

func TestReplayEndpointReopensTimeout(t *testing.T) {
	handler := newTestHandler(t)
	server := httptest.NewServer(handler)
	defer server.Close()

	mustGet := func(path string) {
		t.Helper()
		resp, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}

	mustGet("/api/async?session=run-9") // 504
	mustGet("/api/async?session=run-9") // 200

	replayResp, err := http.Post(server.URL+"/api/replay?session=run-9", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	if replayResp.StatusCode != http.StatusOK {
		t.Fatalf("replay expected 200, got %d", replayResp.StatusCode)
	}
	_ = replayResp.Body.Close()

	resp, err := http.Get(server.URL + "/api/async?session=run-9")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("after replay expected 504 again, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	logsResp, err := http.Get(server.URL + "/api/logs?session=run-9")
	if err != nil {
		t.Fatal(err)
	}
	defer logsResp.Body.Close()
	logsBody, _ := io.ReadAll(logsResp.Body)
	var logs struct {
		Logs []CallLog `json:"logs"`
	}
	if err := json.Unmarshal(logsBody, &logs); err != nil {
		t.Fatal(err)
	}
	if len(logs.Logs) != 1 || !logs.Logs[0].TimedOut || logs.Logs[0].Attempt != 1 {
		t.Fatalf("old logs must be cleared, only the new timeout remains: %+v", logs.Logs)
	}
}

func TestResetAndHealthAndStatic(t *testing.T) {
	handler := newTestHandler(t)
	server := httptest.NewServer(handler)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health expected 200, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	resp, _ = http.Get(server.URL + "/api/async?session=z")
	_ = resp.Body.Close()

	resetResp, err := http.Post(server.URL+"/api/reset", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resetResp.Body.Close()

	logsResp, err := http.Get(server.URL + "/api/logs")
	if err != nil {
		t.Fatal(err)
	}
	defer logsResp.Body.Close()
	logsBody, _ := io.ReadAll(logsResp.Body)
	var logs struct {
		Logs []CallLog `json:"logs"`
	}
	if err := json.Unmarshal(logsBody, &logs); err != nil {
		t.Fatal(err)
	}
	if len(logs.Logs) != 0 {
		t.Fatalf("reset did not clear logs: %+v", logs.Logs)
	}

	indexResp, err := http.Get(server.URL + "/index.html")
	if err != nil {
		t.Fatal(err)
	}
	defer indexResp.Body.Close()
	if indexResp.StatusCode != http.StatusOK {
		t.Fatalf("static file expected 200, got %d", indexResp.StatusCode)
	}
}

func TestImageAndFontEndpoints(t *testing.T) {
	handler := newTestHandler(t)
	server := httptest.NewServer(handler)
	defer server.Close()

	resp, err := http.Get(server.URL + "/api/image?session=img&w=200&h=100&label=hero")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("first image call is also the one-shot timeout: got %d", resp.StatusCode)
	}

	resp2, err := http.Get(server.URL + "/api/image?session=img")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	if ct := resp2.Header.Get("Content-Type"); ct != "image/svg+xml" {
		t.Fatalf("expected svg content type, got %q", ct)
	}

	resp3, err := http.Get(server.URL + "/api/font?session=font")
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("font session first call should time out, got %d", resp3.StatusCode)
	}
	resp4, err := http.Get(server.URL + "/api/font?session=font")
	if err != nil {
		t.Fatal(err)
	}
	defer resp4.Body.Close()
	if ct := resp4.Header.Get("Content-Type"); ct != "font/ttf" {
		t.Fatalf("expected font content type, got %q", ct)
	}
}
