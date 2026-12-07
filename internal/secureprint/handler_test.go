package secureprint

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
	store := NewStore()
	for _, doc := range SampleDocuments() {
		store.PutDocument(doc)
	}
	return NewHandler(store).Routes()
}

func postJSON(t *testing.T, h http.Handler, path string, body string) (int, Envelope) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var env Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	return rec.Code, env
}

func TestAPIOrchestrateOKAndSanitized(t *testing.T) {
	h := newTestServer(t)
	code, env := postJSON(t, h, "/api/orchestrate",
		`{"documentId":"doc-1001","policy":{"mode":"redact","pageSize":2}}`)
	if code != http.StatusOK || env.Status != StatusOK {
		t.Fatalf("expected OK envelope, got %d %s", code, env.Status)
	}
	raw, _ := json.Marshal(env.Data)
	text := string(raw)
	for _, banned := range []string{"<script", "onerror", "javascript:", "310101199001011234", "6222 0202"} {
		if strings.Contains(text, banned) {
			t.Errorf("print payload must not contain %q", banned)
		}
	}
	if !strings.Contains(text, redactMarker) {
		t.Error("redacted marker missing from print payload")
	}
}

func TestAPIEmptyResultHasExplicitStatus(t *testing.T) {
	h := newTestServer(t)
	code, env := postJSON(t, h, "/api/orchestrate",
		`{"documentId":"doc-empty","policy":{}}`)
	if code != http.StatusOK || env.Status != StatusEmpty {
		t.Fatalf("empty sample must return explicit EMPTY status, got %d %s", code, env.Status)
	}
	if env.Data != nil {
		t.Fatal("empty response must carry no data")
	}
}

func TestAPIVerifyConflictAfterConcurrentEdit(t *testing.T) {
	store := NewStore()
	for _, doc := range SampleDocuments() {
		store.PutDocument(doc)
	}
	h := NewHandler(store).Routes()

	_, env := postJSON(t, h, "/api/orchestrate",
		`{"documentId":"doc-1001","policy":{"mode":"redact"}}`)
	data, _ := json.Marshal(env.Data)
	var preview previewData
	_ = json.Unmarshal(data, &preview)

	postJSON(t, h, "/api/dev/bump?documentId=doc-1001", "")

	req := httptest.NewRequest(http.MethodPost, "/api/print/"+preview.Version+"/verify", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 conflict, got %d", rec.Code)
	}
	var verifyEnv Envelope
	_ = json.Unmarshal(rec.Body.Bytes(), &verifyEnv)
	if verifyEnv.Status != StatusConflict {
		t.Fatalf("expected CONFLICT status, got %s", verifyEnv.Status)
	}
}

func TestAPIRestoreReturnsFullDocument(t *testing.T) {
	h := newTestServer(t)
	_, env := postJSON(t, h, "/api/orchestrate",
		`{"documentId":"doc-1001","policy":{"mode":"remove"}}`)
	data, _ := json.Marshal(env.Data)
	var preview previewData
	_ = json.Unmarshal(data, &preview)

	code, restoreEnv := postJSON(t, h, "/api/restore",
		`{"version":"`+preview.Version+`"}`)
	if code != http.StatusOK || restoreEnv.Status != StatusOK {
		t.Fatalf("restore failed: %d %s", code, restoreEnv.Status)
	}
	raw, _ := json.Marshal(restoreEnv.Data)
	if !strings.Contains(string(raw), "310101199001011234") {
		t.Fatal("restored document must contain the full sensitive value")
	}
}
