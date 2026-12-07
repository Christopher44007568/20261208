package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTestEndpointReturnsFailureWithClearStatus(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/test-endpoint?component=widget-card&version=1.0.0", nil)
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("期望状态码 503，实际 %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if body["status"] != "failed" {
		t.Fatalf("期望明确状态 status=failed，实际 %v", body["status"])
	}
	if body["code"] != "PROBE_TEST_ENDPOINT_FAILURE" {
		t.Fatalf("缺少失败错误码，实际 %v", body["code"])
	}
	if body["version"] != "1.0.0" {
		t.Fatalf("应回显来源版本，实际 %v", body["version"])
	}
}

func TestBusinessEventsAndDiagnosticsAreSeparated(t *testing.T) {
	mux := newMux()

	post := func(path, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	if rec := post("/api/events", `{"event":"submit-order"}`); rec.Code != http.StatusCreated {
		t.Fatalf("业务事件写入失败: %d", rec.Code)
	}
	if rec := post("/api/diagnostics", `{"kind":"component-state-probe","sourceVersion":"1.0.0"}`); rec.Code != http.StatusCreated {
		t.Fatalf("诊断信息写入失败: %d", rec.Code)
	}

	get := func(path string) map[string]any {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s 响应不是合法 JSON: %v", path, err)
		}
		return body
	}

	events := get("/api/events")["items"].([]any)
	diags := get("/api/diagnostics")["items"].([]any)
	if len(events) != 1 || events[0].(map[string]any)["event"] != "submit-order" {
		t.Fatalf("业务事件存储被污染: %v", events)
	}
	if len(diags) != 1 || diags[0].(map[string]any)["kind"] != "component-state-probe" {
		t.Fatalf("诊断信息存储被污染: %v", diags)
	}
	for _, item := range events {
		if _, ok := item.(map[string]any)["kind"]; ok {
			t.Fatalf("诊断记录不应出现在业务事件中: %v", item)
		}
	}
}
