package httpapi

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Christopher44007568/20261208/internal/domain"
	"github.com/Christopher44007568/20261208/internal/simulator"
	"github.com/Christopher44007568/20261208/internal/store"
)

type testApp struct {
	server *httptest.Server
	sim    *simulator.Simulator
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	ds, err := domain.DefaultDataset()
	if err != nil {
		t.Fatal(err)
	}
	sim := simulator.New(ds, 4*time.Millisecond)
	st := store.New()
	api := New(ds, sim, st)
	server := httptest.NewServer(api.Handler(nil))
	app := &testApp{server: server, sim: sim}
	t.Cleanup(func() {
		server.Close()
		sim.Close()
	})
	return app
}

func (a *testApp) post(t *testing.T, path string, payload any) (*http.Response, []byte) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(a.server.URL+path, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, data
}

func (a *testApp) get(t *testing.T, path string) (*http.Response, []byte) {
	t.Helper()
	resp, err := http.Get(a.server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, data
}

func TestHealthAndVersions(t *testing.T) {
	app := newTestApp(t)
	resp, body := app.get(t, "/api/health")
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("health failed: %d %s", resp.StatusCode, body)
	}
	_, body = app.get(t, "/api/versions")
	if !strings.Contains(string(body), `"id":"v1"`) || !strings.Contains(string(body), `"id":"v4"`) {
		t.Fatalf("versions missing: %s", body)
	}
}

func TestCompareEndpointReturnsQueuedTiming(t *testing.T) {
	app := newTestApp(t)
	resp, body := app.post(t, "/api/simulator/compare", map[string]any{
		"left": "v1", "right": "v2", "clientRequestId": "test-1", "reason": "initial",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("compare failed: %d %s", resp.StatusCode, body)
	}
	var payload struct {
		Status     string             `json:"status"`
		Comparison *domain.Comparison `json:"comparison"`
		Sim        simulator.CallMeta `json:"sim"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Sim.Sequence == 0 || payload.Sim.ResponseTimeMs == 0 || payload.Sim.QueueWaitMs < 0 {
		t.Fatalf("timing metadata missing: %+v", payload.Sim)
	}
	if len(payload.Comparison.Rows) != 12 {
		t.Fatalf("expected 12 union rows, got %d", len(payload.Comparison.Rows))
	}
}

func TestConcurrentCompareCallsAreQueuedIndividually(t *testing.T) {
	app := newTestApp(t)
	const count = 6
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, body := app.post(t, "/api/simulator/compare", map[string]any{
				"left": "v2", "right": "v3", "clientRequestId": "concurrent",
			})
			if resp.StatusCode != 200 {
				t.Errorf("compare %d failed: %d %s", i, resp.StatusCode, body)
			}
		}(i)
	}
	wg.Wait()
	_, body := app.get(t, "/api/simulator/log")
	var payload struct {
		Calls []simulator.LogEntry `json:"calls"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Calls) != count {
		t.Fatalf("expected %d calls, got %d", count, len(payload.Calls))
	}
	seen := map[string]bool{}
	for i, call := range payload.Calls {
		if call.Sequence != int64(i+1) || seen[call.RequestID] {
			t.Fatalf("queue order/identity broken at %d: %+v", i, call)
		}
		seen[call.RequestID] = true
	}
}

func TestNotesAPIKeepsVersionScopesIsolated(t *testing.T) {
	app := newTestApp(t)
	batch := map[string]any{
		"left": "v1", "right": "v2", "text": "金额需要财务复核", "kind": "review",
		"targets": []map[string]string{{"entityId": "E-1002", "columnKey": "amount"}},
	}
	resp, body := app.post(t, "/api/notes/batch", batch)
	if resp.StatusCode != 201 {
		t.Fatalf("batch note failed: %d %s", resp.StatusCode, body)
	}
	batch["left"], batch["right"] = "v2", "v3"
	batch["text"] = "发布版本备注"
	if resp, body := app.post(t, "/api/notes/batch", batch); resp.StatusCode != 201 {
		t.Fatalf("second scope failed: %d %s", resp.StatusCode, body)
	}

	_, body = app.get(t, "/api/notes?left=v1&right=v2")
	if !strings.Contains(string(body), "金额需要财务复核") {
		t.Fatalf("first scope notes missing: %s", body)
	}
	if strings.Contains(string(body), "发布版本备注") {
		t.Fatalf("other scope leaked into current notes: %s", body)
	}
}

func TestLayoutAPIRoundTrip(t *testing.T) {
	app := newTestApp(t)
	state := map[string]any{
		"filters":       map[string]any{"statuses": []string{"changed"}},
		"pinnedRows":    []string{"E-1002", "E-1008"},
		"pinnedColumns": []string{"amount"},
		"columnWidths":  map[string]int{"amount": 180},
	}
	req, _ := http.NewRequest(http.MethodPut, app.server.URL+"/api/layout", bytes.NewReader(mustJSON(t, map[string]any{
		"left": "v2", "right": "v3", "state": state,
	})))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("put layout failed: %d", resp.StatusCode)
	}
	_, body := app.get(t, "/api/layout?left=v2&right=v3")
	if !strings.Contains(string(body), `"found":true`) || !strings.Contains(string(body), "E-1008") {
		t.Fatalf("layout not restored: %s", body)
	}
}

func TestExportCSVKeepsBothSources(t *testing.T) {
	app := newTestApp(t)
	resp, body := app.get(t, "/api/export/diff?left=v3&right=v4&format=csv&statuses=changed")
	if resp.StatusCode != 200 {
		t.Fatalf("export failed: %d %s", resp.StatusCode, body)
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(body, []byte("\ufeff"))))
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) < 2 {
		t.Fatalf("expected exported diff rows, got %d", len(records))
	}
	header := records[0]
	want := []string{"left_version_id", "left_value", "right_version_id", "right_value"}
	for _, key := range want {
		found := false
		for _, value := range header {
			if value == key {
				found = true
			}
		}
		if !found {
			t.Fatalf("header missing %s: %v", key, header)
		}
	}
	if records[1][5] != "v3" || records[1][8] != "v4" {
		t.Fatalf("both source versions missing in record: %v", records[1])
	}
}

func TestExportJSONHasSourceObjects(t *testing.T) {
	app := newTestApp(t)
	resp, body := app.get(t, "/api/export/diff?left=v1&right=v2&format=json&statuses=changed")
	if resp.StatusCode != 200 {
		t.Fatalf("export failed: %d %s", resp.StatusCode, body)
	}
	var doc exportDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Sources.Left.Version != "v1" || doc.Sources.Right.Version != "v2" {
		t.Fatalf("source objects wrong: %+v", doc.Sources)
	}
	if len(doc.Cells) == 0 {
		t.Fatal("expected diff cells")
	}
	for _, cell := range doc.Cells {
		if cell.Left.Version != "v1" || cell.Right.Version != "v2" {
			t.Fatalf("cell lost source: %+v", cell)
		}
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
