package model

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseEnvelopeArrayAndJSONL(t *testing.T) {
	envelope := []byte(`{"csp-report":{"document-uri":"https://a.test/p","blocked-uri":"https://x.test/a.js","effective-directive":"script-src","violated-directive":"script-src 'self'"}}`)
	res, err := ParsePayload(envelope)
	if err != nil || res.Format != "csp-report" || len(res.Reports) != 1 {
		t.Fatalf("envelope parse failed: %v %+v", err, res)
	}

	arr := []byte(`[{"csp-report":{"document-uri":"https://a.test","blocked-uri":"inline","effective-directive":"style-src"}},{"document-uri":"https://b.test","blocked-uri":"https://y.test","effective-directive":"img-src"}]`)
	res, err = ParsePayload(arr)
	if err != nil || res.Format != "json-array" || len(res.Reports) != 2 {
		t.Fatalf("array parse failed: %v %+v", err, res)
	}

	jsonl := []byte("{\"document-uri\":\"https://a.test\",\"blocked-uri\":\"https://1.test\",\"effective-directive\":\"script-src\"}\n{\"document-uri\":\"https://b.test\",\"blocked-uri\":\"https://2.test\",\"effective-directive\":\"style-src\"}\n")
	res, err = ParsePayload(jsonl)
	if err != nil || res.Format != "jsonl" || len(res.Reports) != 2 {
		t.Fatalf("jsonl parse failed: %v %+v", err, res)
	}

	if _, err := ParsePayload([]byte("not json at all")); err == nil {
		t.Fatal("expected error for unparseable payload")
	}
}

func TestNewEventStableIDAndPolicyHash(t *testing.T) {
	rep := CSPReport{
		DocumentURI:        "https://shop.example.com/cart",
		BlockedURI:         "https://tracker.example.org/a.js",
		EffectiveDirective: "script-src",
		ViolatedDirective:  "script-src 'self' https://tracker.example.org",
		OriginalPolicy:     "script-src 'self'",
	}
	now := time.Date(2026, 12, 8, 1, 2, 3, 0, time.UTC)
	e1 := NewEvent(rep, "batch-1", "x.json", now)
	e2 := NewEvent(rep, "batch-2", "y.json", now)
	if e1.ID != e2.ID {
		t.Fatal("identical reports must produce stable dedupe IDs")
	}
	if e1.CapturedPolicyHash != PolicyHash("  script-src 'self'  ") {
		t.Fatalf("policy hash should trim whitespace: %s vs %s", e1.CapturedPolicyHash, PolicyHash("script-src 'self'"))
	}
	if e1.PageHost != "shop.example.com" || e1.ResourceHost != "tracker.example.org" {
		t.Fatalf("host extraction wrong: %s %s", e1.PageHost, e1.ResourceHost)
	}
	inline := NewEvent(CSPReport{DocumentURI: "https://a.test", BlockedURI: "inline", EffectiveDirective: "style-src"}, "b", "f", now)
	if inline.ResourceHost != "(inline)" {
		t.Fatalf("inline resource host = %q", inline.ResourceHost)
	}
}

func TestSampleFixtureParses(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "sample-csp-reports.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("sample fixture not found relative to package: %v", err)
	}
	res, err := ParsePayload(b)
	if err != nil {
		t.Fatalf("sample fixture parse: %v", err)
	}
	if len(res.Reports) < 10 {
		t.Fatalf("expected a rich fixture, got %d reports", len(res.Reports))
	}
}
