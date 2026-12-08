package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"multidim-query-builder/internal/builder"
	"multidim-query-builder/internal/store"
	"multidim-query-builder/internal/stub"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "samples.json"))
	if err != nil {
		t.Fatalf("read samples: %v", err)
	}
	var samples builder.SampleData
	if err := json.Unmarshal(raw, &samples); err != nil {
		t.Fatalf("parse samples: %v", err)
	}
	static := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "static-ok")
	})
	return New(samples, stub.New(stub.ModeHealthy), store.New(), 0, static)
}

func postJSON(t *testing.T, client *http.Client, url string, payload any) (int, map[string]any) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("post %s: %v", url, err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return response.StatusCode, decoded
}

func TestStubFailureToggleAndRetryEvaluate(t *testing.T) {
	server := newTestServer(t)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	client := &http.Client{Timeout: 2 * time.Second}

	response, err := client.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", response.StatusCode)
	}
	response.Body.Close()

	status, payload := postJSON(t, client, ts.URL+"/api/stub/mode", map[string]string{"mode": "failure"})
	if status != http.StatusOK || payload["ok"] != true {
		t.Fatalf("toggle failure failed: %d %v", status, payload)
	}
	status, payload = postJSON(t, client, ts.URL+"/api/builder/evaluate", map[string]any{"query": map[string]any{}})
	if status != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d payload=%v", status, payload)
	}
	errorBody, _ := payload["error"].(map[string]any)
	if errorBody["code"] != "BUILDER_STUB_FAILURE" || errorBody["retryable"] != true {
		t.Fatalf("unexpected stub error: %v", errorBody)
	}

	_, _ = postJSON(t, client, ts.URL+"/api/stub/mode", map[string]string{"mode": "healthy"})
	query := map[string]any{
		"root": map[string]any{
			"id": "root", "kind": "group", "logic": "and",
			"children": []any{
				map[string]any{"id": "c_all", "kind": "condition", "field": "amount", "operator": "between", "min": "0", "max": "10000"},
			},
		},
	}
	status, payload = postJSON(t, client, ts.URL+"/api/builder/evaluate", map[string]any{"query": query, "delayMs": 0})
	if status != http.StatusOK {
		t.Fatalf("retry evaluate status = %d payload=%v", status, payload)
	}
	data, _ := payload["data"].(map[string]any)
	if data["count"] != float64(24) {
		t.Fatalf("expected all 24 samples, got %v", data["count"])
	}

	staticResponse, err := client.Get(ts.URL + "/index.html")
	if err != nil {
		t.Fatal(err)
	}
	defer staticResponse.Body.Close()
	if staticResponse.StatusCode != http.StatusOK {
		t.Fatalf("static status = %d", staticResponse.StatusCode)
	}
}

func TestSavedQueryLifecycle(t *testing.T) {
	server := newTestServer(t)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	client := &http.Client{Timeout: 2 * time.Second}

	status, payload := postJSON(t, client, ts.URL+"/api/queries", builder.SaveRequest{
		Name:        "测试保存",
		ResultCount: 8,
		Total:       24,
		Query: builder.Query{
			Name: "测试查询",
			Root: builder.Node{
				ID: "root", Kind: "group", Logic: "and",
				Children: []builder.Node{{ID: "c_amount", Kind: "condition", Field: "amount", Operator: "gte", Value: "0"}},
			},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("save status = %d payload=%v", status, payload)
	}
	data := payload["data"].(map[string]any)
	saved := data["savedQuery"].(map[string]any)
	id, _ := saved["id"].(string)
	if id == "" {
		t.Fatalf("missing saved id: %v", saved)
	}

	listResponse, err := client.Get(ts.URL + "/api/queries")
	if err != nil {
		t.Fatal(err)
	}
	var listPayload map[string]any
	_ = json.NewDecoder(listResponse.Body).Decode(&listPayload)
	listResponse.Body.Close()
	queries := listPayload["data"].(map[string]any)["queries"].([]any)
	if len(queries) != 1 {
		t.Fatalf("expected one saved query, got %d", len(queries))
	}

	deleteRequest, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/queries/"+id, nil)
	deleteResponse, err := client.Do(deleteRequest)
	if err != nil {
		t.Fatal(err)
	}
	deleteResponse.Body.Close()
	if deleteResponse.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d", deleteResponse.StatusCode)
	}

	deleteRequest2, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/queries/"+id, nil)
	deleteResponse2, err := client.Do(deleteRequest2)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteResponse2.Body.Close()
	if deleteResponse2.StatusCode != http.StatusNotFound {
		t.Fatalf("second delete expected 404, got %d", deleteResponse2.StatusCode)
	}
}

func TestInvalidStubMode(t *testing.T) {
	server := newTestServer(t)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	status, payload := postJSON(t, &http.Client{}, ts.URL+"/api/stub/mode", map[string]string{"mode": "broken"})
	if status != http.StatusBadRequest || payload["ok"] != false {
		t.Fatalf("expected 400 envelope, got %d %v", status, payload)
	}
}
