package snapcmp

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestServer(t *testing.T, delay time.Duration) (*httptest.Server, *Service) {
	t.Helper()
	svc := NewService()
	svc.StageDelay = delay
	srv := httptest.NewServer(NewRouter(svc, nil))
	t.Cleanup(srv.Close)
	return srv, svc
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, url, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求 %s %s 失败: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	return resp.StatusCode, parsed, raw
}

func TestHealthAndFixedResponseEndpoint(t *testing.T) {
	srv, svc := newTestServer(t, time.Millisecond)
	status, body, _ := doJSON(t, "GET", srv.URL+"/api/healthz", nil)
	if status != 200 || body["status"] != "ok" {
		t.Fatalf("healthz 异常: %d %v", status, body)
	}

	resp1, err := http.Get(srv.URL + "/api/integration/test-response")
	if err != nil {
		t.Fatal(err)
	}
	raw1, _ := io.ReadAll(resp1.Body)
	resp1.Body.Close()
	resp2, _ := http.Get(srv.URL + "/api/integration/test-response")
	raw2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if !bytes.Equal(raw1, raw2) || !bytes.Equal(raw1, svc.FixtureBytes()) {
		t.Fatal("固定测试响应两次请求或与服务字节不一致")
	}
	if resp1.Header.Get("X-Test-Response") == "" {
		t.Fatal("缺少固定响应标识头")
	}
}

func TestVersionEndpointsAndCompareConflict(t *testing.T) {
	srv, _ := newTestServer(t, time.Millisecond)
	status, body, _ := doJSON(t, "GET", srv.URL+"/api/integration/version", nil)
	if status != 200 || body["version"] != FixtureVersion {
		t.Fatalf("初始版本异常: %d %v", status, body)
	}
	status, body, _ = doJSON(t, "POST", srv.URL+"/api/integration/version/bump", nil)
	if status != 200 || body["version"] != "snapcmp-fixture-v2" {
		t.Fatalf("bump 异常: %d %v", status, body)
	}
	status, body, _ = doJSON(t, "POST", srv.URL+"/api/integration/compare", map[string]any{"baseVersion": FixtureVersion})
	if status != 409 || body["status"] != "version_conflict" {
		t.Fatalf("旧版本对比应 409 conflict，实际 %d %v", status, body)
	}
	if body["currentVersion"] != "snapcmp-fixture-v2" {
		t.Fatalf("冲突响应应带当前版本: %v", body)
	}
	status, body, _ = doJSON(t, "POST", srv.URL+"/api/integration/compare", map[string]any{"baseVersion": "snapcmp-fixture-v2"})
	if status != 200 || body["status"] != "ok" {
		t.Fatalf("新版本对比应成功: %d %v", status, body)
	}
	result, _ := body["result"].(map[string]any)
	if result["changeCount"].(float64) == 0 {
		t.Fatal("对比结果应有差异")
	}
}

func TestValidateEndpointLocatesFields(t *testing.T) {
	srv, _ := newTestServer(t, time.Millisecond)
	corrupt := map[string]any{
		"id": "x",
		"state": map[string]any{
			"route":     map[string]any{"hash": "#/o", "path": "/o", "query": map[string]any{}},
			"filters":   map[string]any{"keyword": "", "status": "nope", "channel": ""},
			"expanded":  []any{"A"},
			"formDraft": map[string]any{"customer": "", "product": "", "quantity": 1, "priority": "low", "note": ""},
			"scroll":    map[string]any{"worklist": 0, "page": 0},
		},
	}
	status, body, raw := doJSON(t, "POST", srv.URL+"/api/snapshots/validate", corrupt)
	if status != 200 {
		t.Fatalf("校验接口应返回 200（校验结果是业务数据），实际 %d", status)
	}
	if body["ok"] != false {
		t.Fatal("损坏文档 ok 应为 false")
	}
	if !strings.Contains(string(raw), "filters.status") || !strings.Contains(string(raw), "invalid_enum") {
		t.Fatalf("响应应包含具体字段路径与错误码: %s", raw)
	}

	status, body, _ = doJSON(t, "POST", srv.URL+"/api/snapshots/validate?strict=1", corrupt)
	if status != 422 {
		t.Fatalf("strict 模式损坏应返回 422，实际 %d", status)
	}
}

func TestDiffEndpoint(t *testing.T) {
	srv, _ := newTestServer(t, time.Millisecond)
	base, head := FixturePair()
	status, body, _ := doJSON(t, "POST", srv.URL+"/api/diff", map[string]any{"base": base, "head": head})
	if status != 200 || body["status"] != "ok" {
		t.Fatalf("diff 接口异常: %d %v", status, body)
	}
	result := body["result"].(map[string]any)
	if result["changeCount"].(float64) == 0 {
		t.Fatal("diff 接口应返回差异")
	}
}

func TestRunHTTPLifecycleAndCancel(t *testing.T) {
	srv, _ := newTestServer(t, 150*time.Millisecond)
	status, body, _ := doJSON(t, "POST", srv.URL+"/api/integration/runs", map[string]any{"baseVersion": FixtureVersion})
	if status != 201 {
		t.Fatalf("创建任务应 201，实际 %d %v", status, body)
	}
	run := body["run"].(map[string]any)
	id := run["id"].(string)

	status, _, _ = doJSON(t, "POST", srv.URL+"/api/integration/runs/"+id+"/cancel", nil)
	if status != 200 {
		t.Fatalf("取消应 200，实际 %d", status)
	}
	deadline := time.Now().Add(3 * time.Second)
	var final map[string]any
	for time.Now().Before(deadline) {
		status, body, _ = doJSON(t, "GET", srv.URL+"/api/integration/runs/"+id, nil)
		if status != 200 {
			t.Fatalf("查询任务异常: %d", status)
		}
		final = body["run"].(map[string]any)
		if final["status"] != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if final["status"] != "canceled" {
		t.Fatalf("任务最终状态应为 canceled，实际 %s（stage=%v）", final["status"], final["stage"])
	}

	status, body, _ = doJSON(t, "GET", srv.URL+"/api/integration/runs/run-missing", nil)
	if status != 404 {
		t.Fatalf("未知任务应 404，实际 %d", status)
	}
}
