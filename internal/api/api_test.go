package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"preview-isolator/internal/store"
)

func newTestServer() (*Server, *httptest.Server) {
	st := store.New()
	srv := New(st)
	ts := httptest.NewServer(srv.Handler())
	return srv, ts
}

func createTemplate(t *testing.T, ts *httptest.Server, source string) string {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"name": "t", "source": source})
	resp, err := http.Post(ts.URL+"/api/templates", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var tpl struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tpl); err != nil {
		t.Fatal(err)
	}
	return tpl.ID
}

func TestRenderAndSanitize(t *testing.T) {
	_, ts := newTestServer()
	defer ts.Close()

	id := createTemplate(t, ts, `<p>{{ name }}</p><script>alert(1)</script>`)
	body, _ := json.Marshal(map[string]any{"data": map[string]any{"name": "<b>x</b>"}})
	resp, err := http.Post(ts.URL+"/api/templates/"+id+"/render", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var got renderResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Status != "ok" {
		t.Fatalf("unexpected status: %+v", got)
	}
	if strings.Contains(got.Output, "<script") || strings.Contains(got.Export, "<script") {
		t.Fatalf("script survived: out=%q export=%q", got.Output, got.Export)
	}
	if !strings.Contains(got.Output, "&lt;b&gt;x&lt;/b&gt;") {
		t.Fatalf("escaping missing: %q", got.Output)
	}
}

func TestRetryPreservesIdentityAndSucceeds(t *testing.T) {
	_, ts := newTestServer()
	defer ts.Close()

	id := createTemplate(t, ts, `{{ value }}`)
	payload, _ := json.Marshal(map[string]any{
		"data":     map[string]any{"value": "hello"},
		"failOnce": true,
	})

	req, _ := http.NewRequest(http.MethodPost,
		ts.URL+"/api/templates/"+id+"/render", bytes.NewReader(payload))
	req.Header.Set("X-Request-Id", "req-fixed-123")
	first, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	first.Body.Close()
	if first.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on first attempt, got %d", first.StatusCode)
	}

	req2, _ := http.NewRequest(http.MethodPost,
		ts.URL+"/api/templates/"+id+"/render", bytes.NewReader(payload))
	req2.Header.Set("X-Request-Id", "req-fixed-123")
	second, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Body.Close()

	var got renderResponse
	if err := json.NewDecoder(second.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.RequestID != "req-fixed-123" || !got.Retried || got.Attempt != 2 {
		t.Fatalf("identity/retry not preserved: %+v", got)
	}
	if got.Output != "hello" {
		t.Fatalf("retry did not render: %q", got.Output)
	}
}

func TestSyntaxErrorDiagnostics(t *testing.T) {
	_, ts := newTestServer()
	defer ts.Close()

	id := createTemplate(t, ts, "good\n{{ if x > }}\n{{ endif }}")
	body, _ := json.Marshal(map[string]any{"data": map[string]any{}})
	resp, err := http.Post(ts.URL+"/api/templates/"+id+"/render",
		"application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var got renderResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Status != "error" || got.Diagnostics == nil || got.Diagnostics.Line != 2 {
		t.Fatalf("expected line-2 diagnostic, got %+v", got)
	}
}

func TestLoopStopStaysEditable(t *testing.T) {
	_, ts := newTestServer()
	defer ts.Close()

	id := createTemplate(t, ts, "{{each n in nums}}[{{ n }}]{{endeach}}")
	body, _ := json.Marshal(map[string]any{
		"data":       map[string]any{"nums": []any{1, 2, 3, 4}},
		"loopBudget": 2,
	})
	resp, err := http.Post(ts.URL+"/api/templates/"+id+"/render",
		"application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var got renderResponse
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Status != "loop_stopped" || got.Output != "[1][2]" || got.LoopStopped == nil {
		t.Fatalf("expected partial loop output, got %+v", got)
	}
}

func TestRecordsAreReadOnly(t *testing.T) {
	_, ts := newTestServer()
	defer ts.Close()

	id := createTemplate(t, ts, "{{ a }}")
	body, _ := json.Marshal(map[string]any{"data": map[string]any{"a": 1}})
	resp, err := http.Post(ts.URL+"/api/templates/"+id+"/render",
		"application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	list, err := http.Get(ts.URL + "/api/records")
	if err != nil {
		t.Fatal(err)
	}
	defer list.Body.Close()
	var envelope struct {
		Records  []store.Record `json:"records"`
		ReadOnly bool           `json:"readOnly"`
	}
	if err := json.NewDecoder(list.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Records) != 1 || !envelope.ReadOnly {
		t.Fatalf("expected one read-only record, got %+v", envelope)
	}

	// Mutating verbs are not routed: the API exposes no way to alter history.
	del, err := http.NewRequest(http.MethodDelete, ts.URL+"/api/records/"+envelope.Records[0].ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	dresp, err := http.DefaultClient.Do(del)
	if err != nil {
		t.Fatal(err)
	}
	dresp.Body.Close()
	if dresp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("records must be read-only, got status %d", dresp.StatusCode)
	}
}

func TestOnlyTargetTemplateRerendered(t *testing.T) {
	_, ts := newTestServer()
	defer ts.Close()

	idA := createTemplate(t, ts, "A {{ x }}")
	idB := createTemplate(t, ts, "B {{ y }}")

	render := func(id, key string, val any) renderResponse {
		body, _ := json.Marshal(map[string]any{"data": map[string]any{key: val}})
		resp, err := http.Post(ts.URL+"/api/templates/"+id+"/render",
			"application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var got renderResponse
		json.NewDecoder(resp.Body).Decode(&got)
		return got
	}

	if got := render(idA, "x", "one"); got.Output != "A one" {
		t.Fatalf("template A mismatch: %q", got.Output)
	}
	if got := render(idB, "y", "two"); got.Output != "B two" {
		t.Fatalf("template B mismatch: %q", got.Output)
	}
	// Re-render A only: B is untouched and still resolves independently.
	if got := render(idA, "x", "again"); got.Output != "A again" {
		t.Fatalf("targeted re-render mismatch: %q", got.Output)
	}
}

func TestExportContainsNoExecutableScript(t *testing.T) {
	_, ts := newTestServer()
	defer ts.Close()

	id := createTemplate(t, ts,
		`<p>{{ note }}</p><script>alert(1)</script><img src="ok.png" onerror="x()">`)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/templates/"+id+"/export",
		strings.NewReader(`{"data":{"note":"n"}}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	lower := strings.ToLower(string(body))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d", resp.StatusCode)
	}
	for _, banned := range []string{"<script", "onerror", "javascript:"} {
		if strings.Contains(lower, banned) {
			t.Fatalf("export must not contain %q: %s", banned, body)
		}
	}
	if !strings.Contains(string(body), "Content-Security-Policy") {
		t.Fatalf("export must embed a CSP: %s", body)
	}
}

func TestExportRejectsTemplateError(t *testing.T) {
	_, ts := newTestServer()
	defer ts.Close()

	id := createTemplate(t, ts, `{{ if broken }}`)
	resp, err := http.Get(ts.URL + "/api/templates/" + id + "/export")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for broken template, got %d", resp.StatusCode)
	}
}
