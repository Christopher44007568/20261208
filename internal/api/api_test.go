package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bidi-punct/internal/bidi"
)

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(New())
	t.Cleanup(srv.Close)
	return srv
}

func postJSON(t *testing.T, url string, body any, out any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return resp
}

func getJSON(t *testing.T, url string, out any) *http.Response {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return resp
}

type applyResponse struct {
	Text         string          `json:"text"`
	CopyText     string          `json:"copyText"`
	Added        bool            `json:"added"`
	Skipped      []bidi.Span     `json:"skipped"`
	Undo         bidi.UndoRecord `json:"undo"`
	ControlCount int             `json:"controlCount"`
}

func TestHealthAndStaticUI(t *testing.T) {
	srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}

	resp, err = http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(resp.Body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "双向标点插入规则器") {
		t.Fatalf("index page missing title: %q", buf.String()[:40])
	}
}

func TestApplyRepeatAndUndoOverHTTP(t *testing.T) {
	srv := newTestServer(t)
	text := "عربي Latin عربي"
	start := len([]rune("عربي "))
	end := start + len([]rune("Latin"))
	rule := bidi.Rule{Kind: bidi.KindBracket, Bracket: "()", Direction: bidi.LTR}

	var first applyResponse
	resp := postJSON(t, srv.URL+"/api/v1/rules/apply", map[string]any{
		"text": text, "start": start, "end": end, "rule": rule,
	}, &first)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("first apply status = %d", resp.StatusCode)
	}
	if !first.Added || first.ControlCount != 2 {
		t.Fatalf("unexpected first result: %+v", first)
	}

	// Select only the inner content on the second click.
	var second applyResponse
	resp = postJSON(t, srv.URL+"/api/v1/rules/apply", map[string]any{
		"text": first.Text, "start": start + 2, "end": end + 2, "rule": rule,
	}, &second)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second apply status = %d", resp.StatusCode)
	}
	if second.Added || second.Text != first.Text || second.ControlCount != first.ControlCount {
		t.Fatalf("duplicate rule accumulated controls: %+v", second)
	}
	if len(second.Skipped) != 1 {
		t.Fatalf("skipped content not recorded: %+v", second.Skipped)
	}

	var undone struct {
		Text     string `json:"text"`
		Restored bool   `json:"restored"`
	}
	resp = postJSON(t, srv.URL+"/api/v1/rules/undo", map[string]any{
		"text": first.Text, "undo": first.Undo,
	}, &undone)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("undo status = %d", resp.StatusCode)
	}
	if !undone.Restored || undone.Text != text {
		t.Fatalf("undo did not restore exact original: %+v", undone)
	}
}

func TestNestedApplyUndoKeepsSkippedLayer(t *testing.T) {
	srv := newTestServer(t)
	text := "نص عربي mixed"
	length := len([]rune(text))

	var quote applyResponse
	postJSON(t, srv.URL+"/api/v1/rules/apply", map[string]any{
		"text":  text,
		"start": 0,
		"end":   length,
		"rule":  bidi.Rule{Kind: bidi.KindQuote, Quote: "curly", Direction: bidi.RTL},
	}, &quote)
	if !quote.Added {
		t.Fatal("quote should apply")
	}

	var outer applyResponse
	postJSON(t, srv.URL+"/api/v1/rules/apply", map[string]any{
		"text":  quote.Text,
		"start": 0,
		"end":   length + 4,
		"rule":  bidi.Rule{Kind: bidi.KindBracket, Bracket: "[]", Direction: bidi.LTR},
	}, &outer)
	if !outer.Added || len(outer.Skipped) == 0 {
		t.Fatalf("outer rule should apply and record skipped isolate: %+v", outer)
	}

	var undone struct {
		Text string `json:"text"`
	}
	postJSON(t, srv.URL+"/api/v1/rules/undo", map[string]any{
		"text": outer.Text, "undo": outer.Undo,
	}, &undone)
	if undone.Text != quote.Text {
		t.Fatalf("one undo should restore the inner layer:\nwant %q\n got %q", quote.Text, undone.Text)
	}
}

func TestUndoRejectsStaleText(t *testing.T) {
	srv := newTestServer(t)
	var first applyResponse
	postJSON(t, srv.URL+"/api/v1/rules/apply", map[string]any{
		"text": "abc", "start": 0, "end": 3,
		"rule": bidi.Rule{Kind: bidi.KindBracket, Bracket: "()", Direction: bidi.Auto},
	}, &first)

	resp := postJSON(t, srv.URL+"/api/v1/rules/undo", map[string]any{
		"text": "changed", "undo": first.Undo,
	}, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale undo status = %d, want 409", resp.StatusCode)
	}
}

func TestInvalidApplyRequest(t *testing.T) {
	srv := newTestServer(t)
	resp := postJSON(t, srv.URL+"/api/v1/rules/apply", map[string]any{
		"text": "abc", "start": 0, "end": 99,
		"rule": bidi.Rule{Kind: bidi.KindBracket, Bracket: "()"},
	}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid selection status = %d", resp.StatusCode)
	}
}

func TestRecordsAreKeyedAndDeterministic(t *testing.T) {
	srv := newTestServer(t)
	var first, second RecordsPayload
	resp := getJSON(t, srv.URL+"/api/v1/records/bidi-punctuation", &first)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("records status = %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Mock-Source") != "local" {
		t.Fatalf("missing local mock header: %q", resp.Header.Get("X-Mock-Source"))
	}
	getJSON(t, srv.URL+"/api/v1/records/bidi-punctuation", &second)
	if len(first.Records) != 3 || len(second.Records) != 3 {
		t.Fatalf("unexpected record count: %d/%d", len(first.Records), len(second.Records))
	}
	if first.GeneratedAt != second.GeneratedAt || first.Records[0].ID != second.Records[0].ID {
		t.Fatal("same business key must return stable records")
	}
	for _, record := range first.Records {
		if record.BusinessKey != "bidi-punctuation" {
			t.Fatalf("record lost business key: %+v", record)
		}
	}
}

func TestUnknownKeyStillReturnsLocalMock(t *testing.T) {
	srv := newTestServer(t)
	var payload RecordsPayload
	resp := getJSON(t, srv.URL+"/api/v1/records/order-42", &payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unknown key status = %d", resp.StatusCode)
	}
	if len(payload.Records) == 0 || payload.Records[0].BusinessKey != "order-42" {
		t.Fatalf("generated records lost key: %+v", payload.Records)
	}
}

func TestRecordRetryFlow(t *testing.T) {
	srv := newTestServer(t)
	url := srv.URL + "/api/v1/records/retry-demo"

	resp, err := http.Get(url + "?attempt=1&failAttempts=2")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("first attempt status = %d, want 503", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("missing Retry-After header")
	}

	var payload RecordsPayload
	resp = getJSON(t, url+"?attempt=2&failAttempts=2", &payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("retry status = %d, want 200", resp.StatusCode)
	}
	if payload.Key != "retry-demo" {
		t.Fatalf("retry lost business key: %+v", payload)
	}
}

func TestRecordKeysAndErrors(t *testing.T) {
	srv := newTestServer(t)
	var keys struct {
		Keys []string `json:"keys"`
	}
	getJSON(t, srv.URL+"/api/v1/records", &keys)
	if len(keys.Keys) != 3 {
		t.Fatalf("unexpected keys: %+v", keys.Keys)
	}

	resp := postJSON(t, srv.URL+"/api/v1/rules/apply", map[string]any{
		"text": "abc", "start": 0, "end": 1,
		"rule": bidi.Rule{Kind: "unknown"},
	}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown rule status = %d", resp.StatusCode)
	}
}

func TestCopyTextStripsGeneratedControls(t *testing.T) {
	srv := newTestServer(t)
	var first applyResponse
	postJSON(t, srv.URL+"/api/v1/rules/apply", map[string]any{
		"text": "ab عربي", "start": 0, "end": 2,
		"rule": bidi.Rule{Kind: bidi.KindQuote, Quote: "guillemet", Direction: bidi.RTL},
	}, &first)
	if strings.ContainsRune(first.CopyText, bidi.FSI) || strings.ContainsRune(first.CopyText, bidi.PDI) {
		t.Fatalf("copy text retained isolates: %q", first.CopyText)
	}
	if !strings.Contains(first.CopyText, "«ab»") {
		t.Fatalf("copy text lost punctuation: %q", first.CopyText)
	}
}

func TestRecordResponseJSONShape(t *testing.T) {
	srv := newTestServer(t)
	resp, err := http.Get(fmt.Sprintf("%s/api/v1/records/rule-presets", srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("unexpected content type: %q", ct)
	}
}
