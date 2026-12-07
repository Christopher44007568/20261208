package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"audio-orchestrator/internal/tone"
)

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	handler, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, rec.Body.String())
	}
	return out
}

func TestHealth(t *testing.T) {
	rec := get(t, newTestServer(t), "/api/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := decode[map[string]any](t, rec)
	if body["status"] != "ok" {
		t.Fatalf("status field = %v, want ok", body["status"])
	}
}

func TestTransitionsVersioned(t *testing.T) {
	h := newTestServer(t)

	v1 := get(t, h, "/api/transitions?version=v1")
	if v1.Code != http.StatusOK {
		t.Fatalf("v1 status = %d", v1.Code)
	}
	cfg1 := decode[TransitionConfig](t, v1)
	if cfg1.Version != "v1" {
		t.Fatalf("version = %q, want v1", cfg1.Version)
	}
	if cfg1.Params["gain"].Default != 0.8 {
		t.Fatalf("v1 gain default = %v, want 0.8", cfg1.Params["gain"].Default)
	}

	v2 := get(t, h, "/api/transitions?version=v2")
	cfg2 := decode[TransitionConfig](t, v2)
	if cfg2.Version != "v2" || cfg2.Params["gain"].Default != 0.6 {
		t.Fatalf("v2 payload mismatch: %+v", cfg2)
	}
}

func TestTransitionsErrors(t *testing.T) {
	h := newTestServer(t)

	missing := get(t, h, "/api/transitions")
	if missing.Code != http.StatusBadRequest {
		t.Fatalf("missing version status = %d, want 400", missing.Code)
	}
	missingBody := decode[map[string]any](t, missing)
	errObj := missingBody["error"].(map[string]any)
	if errObj["code"] != "missing_version" || errObj["message"] == "" {
		t.Fatalf("missing version error body = %v", missingBody)
	}

	unknown := get(t, h, "/api/transitions?version=v9")
	if unknown.Code != http.StatusBadRequest {
		t.Fatalf("unknown version status = %d, want 400", unknown.Code)
	}
	unknownBody := decode[map[string]any](t, unknown)
	if unknownBody["error"].(map[string]any)["code"] != "unknown_version" {
		t.Fatalf("unknown version body = %v", unknownBody)
	}
}

func TestSources(t *testing.T) {
	rec := get(t, newTestServer(t), "/api/sources")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decode[struct {
		Sources []Source `json:"sources"`
	}](t, rec)
	if len(body.Sources) != 2 || body.Sources[0].ID != "src-a" {
		t.Fatalf("sources = %+v", body.Sources)
	}
}

func TestProcessingModuleScenarios(t *testing.T) {
	h := newTestServer(t)

	ok := get(t, h, "/api/processing-module")
	okBody := decode[map[string]any](t, ok)
	if okBody["status"] != "loaded" {
		t.Fatalf("default scenario = %v, want loaded", okBody)
	}

	fail := get(t, h, "/api/processing-module?scenario=fail_init")
	if fail.Code != http.StatusOK {
		t.Fatalf("fail scenario status = %d", fail.Code)
	}
	failBody := decode[map[string]any](t, fail)
	if failBody["status"] != "failed" || failBody["reason"] == "" {
		t.Fatalf("fail body must carry an explainable reason: %v", failBody)
	}

	bad := get(t, h, "/api/processing-module?scenario=nope")
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad scenario status = %d, want 400", bad.Code)
	}
}

func TestToneWAV(t *testing.T) {
	rec := get(t, newTestServer(t), "/audio/src-a.wav")
	if rec.Code != http.StatusOK {
		t.Fatalf("tone status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "audio/wav" {
		t.Fatalf("content-type = %q, want audio/wav", ct)
	}
	body := rec.Body.Bytes()
	if len(body) < 44 || string(body[0:4]) != "RIFF" || string(body[8:12]) != "WAVE" {
		t.Fatalf("response is not a WAV file, head = % x", body[:min(12, len(body))])
	}
}

func TestToneSynthesis(t *testing.T) {
	sine := tone.Sine(440)
	if len(sine) != 44100*3 {
		t.Fatalf("sine length = %d, want %d", len(sine), 44100*3)
	}
	if sine[0] != 0 {
		t.Fatalf("edge fade should start at zero, got %v", sine[0])
	}
}
