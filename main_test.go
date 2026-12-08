package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func request(t *testing.T, method, path, body string, target http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == "" {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader([]byte(body))
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	target.ServeHTTP(recorder, req)
	return recorder
}

func decodeJSON(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode JSON: %v; body=%s", err, recorder.Body.String())
	}
	return payload
}

func TestHealthIsLocalAndPure(t *testing.T) {
	response := request(t, http.MethodGet, "/api/health", "", newHandler())
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	payload := decodeJSON(t, response)
	if payload["ok"] != true {
		t.Fatalf("ok = %v", payload["ok"])
	}
	if payload["externalResources"] != false {
		t.Fatalf("externalResources = %v", payload["externalResources"])
	}
}

func TestTargetCatalogContainsVersionedSensitiveTarget(t *testing.T) {
	response := request(t, http.MethodGet, "/api/stub/targets", "", newHandler())
	payload := decodeJSON(t, response)
	if payload["selectionChanged"] != false {
		t.Fatalf("selectionChanged = %v", payload["selectionChanged"])
	}
	targets, ok := payload["targets"].([]any)
	if !ok || len(targets) == 0 {
		t.Fatalf("targets missing: %v", payload["targets"])
	}
	foundSensitive := false
	for _, raw := range targets {
		target, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if target["id"] == "card-secret" && target["sensitive"] == true {
			foundSensitive = true
		}
		if versions, ok := target["versions"].([]any); !ok || len(versions) < 2 {
			t.Fatalf("target %v has no versioned contract", target["id"])
		}
	}
	if !foundSensitive {
		t.Fatal("card-secret is not marked sensitive")
	}
}

func TestReplayValidationSuppressesSubmit(t *testing.T) {
	body := `{
		"traceId":"trace-1",
		"events":[
			{"id":"evt-1","type":"click","targetId":"submit-order","targetVersion":2,"sensitive":false}
		],
		"checkpoints":[{"id":"cp-0","eventIndex":-1}]
	}`
	response := request(t, http.MethodPost, "/api/stub/replay", body, newHandler())
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", response.Code, response.Body.String())
	}
	payload := decodeJSON(t, response)
	if payload["externalResources"] != false || payload["selectionChanged"] != false {
		t.Fatalf("stub performed non-local work: %v", payload)
	}
	if payload["sideEffectsPerformed"] != false {
		t.Fatalf("sideEffectsPerformed = %v", payload["sideEffectsPerformed"])
	}
	findings, ok := payload["findings"].(map[string]any)
	if !ok {
		t.Fatalf("findings missing: %v", payload)
	}
	if findings["submitSuppressed"] != float64(1) {
		t.Fatalf("submitSuppressed = %v", findings["submitSuppressed"])
	}
}

func TestReplayValidationRejectsSensitivePayload(t *testing.T) {
	body := `{
		"traceId":"trace-2",
		"events":[
			{"id":"evt-1","type":"keyboard","targetId":"card-secret","targetVersion":1,"sensitive":true,"key":"secret-value"}
		],
		"checkpoints":[]
	}`
	response := request(t, http.MethodPost, "/api/stub/replay", body, newHandler())
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d; body = %s", response.Code, response.Body.String())
	}
	payload := decodeJSON(t, response)
	findings := payload["findings"].(map[string]any)
	rejected := findings["rejected"].([]any)
	if len(rejected) == 0 || !strings.Contains(rejected[0].(string), "sensitive_payload") {
		t.Fatalf("rejected = %v", rejected)
	}
}

func TestReplayValidationRejectsUnknownTarget(t *testing.T) {
	body := `{"traceId":"trace-3","events":[{"id":"evt-1","type":"click","targetId":"missing","targetVersion":1}],"checkpoints":[]}`
	response := request(t, http.MethodPost, "/api/stub/replay", body, newHandler())
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d; body = %s", response.Code, response.Body.String())
	}
	payload := decodeJSON(t, response)
	findings := payload["findings"].(map[string]any)
	rejected := findings["rejected"].([]any)
	if len(rejected) == 0 || !strings.Contains(rejected[0].(string), "unknown_target") {
		t.Fatalf("rejected = %v", rejected)
	}
}

func TestStubMethodsAreRestricted(t *testing.T) {
	response := request(t, http.MethodPost, "/api/health", "", newHandler())
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", response.Code)
	}
	if allow := response.Header().Get("Allow"); allow != http.MethodGet {
		t.Fatalf("Allow = %q", allow)
	}
}

func TestIndexHasSecurityHeaders(t *testing.T) {
	response := request(t, http.MethodGet, "/", "", newHandler())
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), "交互轨迹重放台") {
		t.Fatal("index page not served")
	}
	csp := response.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "connect-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("unexpected CSP: %q", csp)
	}
}
