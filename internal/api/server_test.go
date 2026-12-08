package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/example/cross-iframe-clipboard-negotiator/internal/api"
	"github.com/example/cross-iframe-clipboard-negotiator/internal/negotiation"
	"github.com/example/cross-iframe-clipboard-negotiator/web"
)

func newTestServer(t *testing.T, scenario negotiation.ScenarioConfig) *httptest.Server {
	t.Helper()
	provider := negotiation.NewScriptedProvider(scenario)
	manager := negotiation.NewManager(provider,
		negotiation.WithRetryBackoff(time.Millisecond, 8*time.Millisecond),
		negotiation.WithDefaultMaxAttempts(3),
		negotiation.WithConcurrency(8),
	)
	server := api.New(manager, web.StaticFS, nil)
	return httptest.NewServer(server.Handler())
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	request, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return response.StatusCode, decoded
}

func baseRequest(id string) map[string]any {
	return map[string]any{
		"requestId":        id,
		"hostSessionId":    "http-test-host",
		"pluginInstanceId": "http-test-plugin",
		"source": map[string]any{
			"id": "source-report", "label": "报表来源插件", "origin": "http://127.0.0.1:18090", "kind": "frame",
		},
		"target": map[string]any{
			"id": "target-editor", "label": "目标编辑器", "origin": "http://127.0.0.1:18090", "kind": "frame",
		},
		"direction": "read",
		"formats":   []string{"text/plain", "application/json"},
	}
}

func waitRequest(t *testing.T, server *httptest.Server, id string, wanted string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		status, payload := doJSON(t, http.MethodGet, server.URL+"/api/negotiations/"+id, nil)
		if status != http.StatusOK {
			t.Fatalf("get request status=%d payload=%v", status, payload)
		}
		request := payload["request"].(map[string]any)
		if request["status"] == wanted {
			return request
		}
		if request["status"] == "failed" || request["status"] == "canceled" || request["status"] == "denied" {
			t.Fatalf("unexpected terminal status %v: %v", request["status"], request["failure"])
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", wanted)
	return nil
}

func TestHealthVersionAndEmbeddedStatic(t *testing.T) {
	server := newTestServer(t, negotiation.ScenarioConfig{Mode: negotiation.ScenarioOK})
	defer server.Close()

	status, health := doJSON(t, http.MethodGet, server.URL+"/api/health", nil)
	if status != http.StatusOK || health["status"] != "ok" {
		t.Fatalf("health=%d %v", status, health)
	}
	status, version := doJSON(t, http.MethodGet, server.URL+"/api/version", nil)
	if status != http.StatusOK || version["protocol"] != negotiation.ProtocolVersion {
		t.Fatalf("version=%d %v", status, version)
	}

	for _, path := range []string{"/", "/frames/plugin.html", "/js/host-app.js", "/js/plugin-page.js", "/styles.css"} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s status=%d", path, response.StatusCode)
		}
		if path == "/" && !strings.Contains(string(body), "跨 iframe 剪贴板协商器") {
			t.Fatal("host page title missing")
		}
		if path == "/js/host-app.js" && !strings.Contains(string(body), "NegotiatorCore") {
			t.Fatal("host module missing negotiator core")
		}
	}
}

func TestNegotiationLifecycleRetryAndErrors(t *testing.T) {
	server := newTestServer(t, negotiation.ScenarioConfig{Mode: negotiation.ScenarioFailOnce})
	defer server.Close()

	status, created := doJSON(t, http.MethodPost, server.URL+"/api/negotiations", baseRequest("req_http_retry"))
	if status != http.StatusCreated || created["ok"] != true {
		t.Fatalf("create status=%d payload=%v", status, created)
	}
	request := created["request"].(map[string]any)
	if request["classKey"] == "" || request["status"] != "created" {
		t.Fatalf("bad created request: %v", request)
	}

	status, executed := doJSON(t, http.MethodPost, server.URL+"/api/negotiations/req_http_retry/execute", map[string]any{})
	if status != http.StatusAccepted || executed["ok"] != true {
		t.Fatalf("execute status=%d payload=%v", status, executed)
	}
	finished := waitRequest(t, server, "req_http_retry", "succeeded")
	if int(finished["attempts"].(float64)) != 2 {
		t.Fatalf("expected retry attempt count 2, got %v", finished["attempts"])
	}
	result := finished["result"].(map[string]any)
	items := result["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("expected two requested formats, got %d", len(items))
	}

	status, conflict := doJSON(t, http.MethodPost, server.URL+"/api/negotiations", func() map[string]any {
		input := baseRequest("req_http_retry")
		input["target"] = map[string]any{"id": "table-zone", "label": "表格区域"}
		return input
	}())
	if status != http.StatusConflict {
		t.Fatalf("expected identity conflict 409, got %d payload=%v", status, conflict)
	}

	status, invalid := doJSON(t, http.MethodPost, server.URL+"/api/negotiations", map[string]any{
		"requestId": "req_bad", "hostSessionId": "h", "pluginInstanceId": "p",
		"source":    map[string]string{"id": "s", "label": "S"},
		"target":    map[string]string{"id": "t", "label": "T"},
		"direction": "copy", "formats": []string{"bad"},
	})
	if status != http.StatusBadRequest || invalid["ok"] != false {
		t.Fatalf("invalid request should be 400, got %d %v", status, invalid)
	}
}

func TestDenyCancelAndScenarioEndpoints(t *testing.T) {
	server := newTestServer(t, negotiation.ScenarioConfig{Mode: negotiation.ScenarioOK})
	defer server.Close()

	status, denied := doJSON(t, http.MethodPost, server.URL+"/api/negotiations", baseRequest("req_http_deny"))
	if status != http.StatusCreated {
		t.Fatalf("create deny fixture: %d %v", status, denied)
	}
	status, deniedBody := doJSON(t, http.MethodPost, server.URL+"/api/negotiations/req_http_deny/deny", map[string]string{"reason": "test reject"})
	if status != http.StatusOK || deniedBody["request"].(map[string]any)["status"] != "denied" {
		t.Fatalf("deny failed: %d %v", status, deniedBody)
	}
	status, executeDenied := doJSON(t, http.MethodPost, server.URL+"/api/negotiations/req_http_deny/execute", map[string]any{})
	if status != http.StatusConflict {
		t.Fatalf("execute denied should conflict, got %d %v", status, executeDenied)
	}

	status, canceledCreate := doJSON(t, http.MethodPost, server.URL+"/api/negotiations", baseRequest("req_http_cancel"))
	if status != http.StatusCreated {
		t.Fatalf("create cancel fixture: %d %v", status, canceledCreate)
	}
	status, canceled := doJSON(t, http.MethodPost, server.URL+"/api/negotiations/req_http_cancel/cancel", map[string]string{"reason": "plugin destroyed"})
	if status != http.StatusOK || canceled["request"].(map[string]any)["status"] != "canceled" {
		t.Fatalf("cancel failed: %d %v", status, canceled)
	}

	status, scenario := doJSON(t, http.MethodPost, server.URL+"/api/scenario", negotiation.ScenarioConfig{
		Mode: negotiation.ScenarioFailAlways,
	})
	if status != http.StatusOK || scenario["scenario"].(map[string]any)["mode"] != "fail-always" {
		t.Fatalf("set scenario failed: %d %v", status, scenario)
	}
	status, current := doJSON(t, http.MethodGet, server.URL+"/api/scenario", nil)
	if status != http.StatusOK || current["scenario"].(map[string]any)["mode"] != "fail-always" {
		t.Fatalf("get scenario failed: %d %v", status, current)
	}

	status, reset := doJSON(t, http.MethodPost, server.URL+"/api/reset", map[string]any{})
	if status != http.StatusOK || reset["ok"] != true {
		t.Fatalf("reset failed: %d %v", status, reset)
	}
}

func TestListFiltersByHostSession(t *testing.T) {
	server := newTestServer(t, negotiation.ScenarioConfig{Mode: negotiation.ScenarioOK})
	defer server.Close()

	first := baseRequest("req_list_a")
	first["hostSessionId"] = "session-a"
	second := baseRequest("req_list_b")
	second["hostSessionId"] = "session-b"
	if status, _ := doJSON(t, http.MethodPost, server.URL+"/api/negotiations", first); status != http.StatusCreated {
		t.Fatal("create first")
	}
	if status, _ := doJSON(t, http.MethodPost, server.URL+"/api/negotiations", second); status != http.StatusCreated {
		t.Fatal("create second")
	}
	status, payload := doJSON(t, http.MethodGet, server.URL+"/api/negotiations?hostSessionId=session-a", nil)
	if status != http.StatusOK {
		t.Fatalf("list status=%d", status)
	}
	requests := payload["requests"].([]any)
	if len(requests) != 1 || requests[0].(map[string]any)["requestId"] != "req_list_a" {
		t.Fatalf("unexpected filtered list: %v", requests)
	}
}
