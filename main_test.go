package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	handler, err := newServer()
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	return handler
}

func postSimulation(t *testing.T, handler http.Handler, request simulateRequest) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/simulate", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func decodeSimulation(t *testing.T, recorder *httptest.ResponseRecorder) simulateResponse {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response simulateResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return response
}

func validRequest() simulateRequest {
	return simulateRequest{
		Version:          defaultVersion,
		ContentDirection: "rtl",
		ContainerMode:    "rtl",
		ScrollModel:      "negative",
		Scope:            "inner",
		Action:           "keyboard",
		Intent:           scrollIntent{Direction: "forward", Distance: 96},
		Before:           scrollMetrics{ScrollLeft: 0, ScrollWidth: 1200, ClientWidth: 400},
		After:            scrollMetrics{ScrollLeft: -96, ScrollWidth: 1200, ClientWidth: 400},
	}
}

func TestSimulateEchoesRequestVersionAndMatchesRTL(t *testing.T) {
	request := validRequest()
	request.Version = "client-compare.2026-12"
	response := decodeSimulation(t, postSimulation(t, newTestServer(t), request))

	if response.Version != request.Version {
		t.Fatalf("response version = %q, want request version %q", response.Version, request.Version)
	}
	if response.Schema != defaultVersion {
		t.Fatalf("schema = %q, want %q", response.Schema, defaultVersion)
	}
	if response.ScrollModel != "negative" {
		t.Fatalf("scroll model = %q, want negative", response.ScrollModel)
	}
	if !response.Comparison.Matches {
		t.Fatalf("comparison drift: %+v", response.Comparison)
	}
	if response.Simulated.ScrollLeft != -96 || response.Simulated.LogicalDelta != 96 {
		t.Fatalf("simulated point = %+v", response.Simulated)
	}
	if response.Direction.ContentOrder != "source-order-locked" {
		t.Fatalf("content order = %q", response.Direction.ContentOrder)
	}
}

func TestSimulateMatchesLTRStep(t *testing.T) {
	request := validRequest()
	request.Version = defaultVersion
	request.ContentDirection = "ltr"
	request.ContainerMode = "ltr"
	request.ScrollModel = "normal"
	request.Scope = "outer"
	request.Action = "programmatic"
	request.Before = scrollMetrics{ScrollLeft: 120, ScrollWidth: 1100, ClientWidth: 350}
	request.After = scrollMetrics{ScrollLeft: 216, ScrollWidth: 1100, ClientWidth: 350}

	response := decodeSimulation(t, postSimulation(t, newTestServer(t), request))
	if !response.Comparison.Matches {
		t.Fatalf("comparison drift: %+v", response.Comparison)
	}
	if response.Simulated.ScrollLeft != 216 {
		t.Fatalf("simulated scrollLeft = %v, want 216", response.Simulated.ScrollLeft)
	}
}

func TestSimulateClampsAtRTLEdge(t *testing.T) {
	request := validRequest()
	request.Before = scrollMetrics{ScrollLeft: -750, ScrollWidth: 1100, ClientWidth: 350}
	request.After = scrollMetrics{ScrollLeft: -750, ScrollWidth: 1100, ClientWidth: 350}
	request.Intent = scrollIntent{Direction: "forward", Distance: 96}

	response := decodeSimulation(t, postSimulation(t, newTestServer(t), request))
	if !response.Comparison.Matches {
		t.Fatalf("edge comparison drift: %+v", response.Comparison)
	}
	if response.Comparison.ExpectedLogical != 750 {
		t.Fatalf("expected logical = %v, want 750", response.Comparison.ExpectedLogical)
	}
}

func TestSimulateReverseModel(t *testing.T) {
	request := validRequest()
	request.ScrollModel = "reverse"
	request.Before = scrollMetrics{ScrollLeft: 800, ScrollWidth: 1200, ClientWidth: 400}
	request.After = scrollMetrics{ScrollLeft: 704, ScrollWidth: 1200, ClientWidth: 400}

	response := decodeSimulation(t, postSimulation(t, newTestServer(t), request))
	if !response.Comparison.Matches {
		t.Fatalf("reverse comparison drift: %+v", response.Comparison)
	}
	if response.Simulated.NativeDelta != -96 {
		t.Fatalf("native delta = %v, want -96", response.Simulated.NativeDelta)
	}
}

func TestSimulateRequiresVersion(t *testing.T) {
	request := validRequest()
	request.Version = ""
	recorder := postSimulation(t, newTestServer(t), request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "version") {
		t.Fatalf("error did not mention version: %s", recorder.Body.String())
	}
}

func TestHealthAndStaticPage(t *testing.T) {
	handler := newTestServer(t)

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d", health.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(health.Body.Bytes(), &payload); err != nil {
		t.Fatalf("health JSON: %v", err)
	}
	if payload["version"] != defaultVersion || payload["engine"] != "go" {
		t.Fatalf("health payload = %+v", payload)
	}

	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
	if page.Code != http.StatusOK {
		t.Fatalf("index status = %d", page.Code)
	}
	if !strings.Contains(page.Body.String(), "RTL 滚动方向调试器") {
		t.Fatalf("index did not contain expected title")
	}
}
