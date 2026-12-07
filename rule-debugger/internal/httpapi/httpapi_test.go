package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ruledebugger/internal/engine"
	"ruledebugger/internal/session"
)

func newTestServer(t *testing.T) (*httptest.Server, http.Handler) {
	t.Helper()
	graph := engine.SampleGraph(1)
	if err := graph.Compile(); err != nil {
		t.Fatal(err)
	}
	h := New(session.NewManager(graph)).Handler()
	return httptest.NewServer(h), h
}

func postJSON(t *testing.T, h http.Handler, path, body, requestID string) (int, envelope) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if requestID != "" {
		req.Header.Set("X-Request-ID", requestID)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	return rec.Code, env
}

func TestSamplePreservesRequestIdentity(t *testing.T) {
	_, h := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/sample", nil)
	req.Header.Set("X-Request-ID", "req-trace-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var env envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if !env.OK || env.RequestID != "req-trace-123" {
		t.Fatalf("请求身份未保留: %+v", env)
	}
}

func TestStartStepCancelFlow(t *testing.T) {
	_, h := newTestServer(t)

	status, env := postJSON(t, h, "/api/debug/start", `{}`, "req-start")
	if status != http.StatusOK || !env.OK {
		t.Fatalf("start 失败: %d %+v", status, env)
	}
	data, _ := json.Marshal(env.Data)
	var startBody struct {
		Session struct {
			ID int64 `json:"id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(data, &startBody); err != nil {
		t.Fatal(err)
	}
	taskID := startBody.Session.ID

	status, env = postJSON(t, h, "/api/debug/step",
		`{"taskId":`+jsonNumber(taskID)+`}`, "req-step")
	if status != http.StatusOK || env.RequestID != "req-step" {
		t.Fatalf("step 失败: %d %+v", status, env)
	}

	status, _ = postJSON(t, h, "/api/debug/cancel",
		`{"taskId":`+jsonNumber(taskID)+`}`, "req-cancel")
	if status != http.StatusOK {
		t.Fatalf("cancel 失败: %d", status)
	}

	status, env = postJSON(t, h, "/api/debug/step",
		`{"taskId":`+jsonNumber(taskID)+`}`, "req-after-cancel")
	if status != http.StatusConflict || env.Error == nil || env.Error.Code != "TASK_CANCELED" {
		t.Fatalf("取消后应返回冲突错误: %d %+v", status, env)
	}
}

func TestVersionBumpRejectsOldTask(t *testing.T) {
	_, h := newTestServer(t)
	_, env := postJSON(t, h, "/api/debug/start", `{}`, "req-old")
	data, _ := json.Marshal(env.Data)
	var startBody struct {
		Session struct {
			ID int64 `json:"id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(data, &startBody); err != nil {
		t.Fatal(err)
	}

	status, _ := postJSON(t, h, "/api/version/bump", `{}`, "req-bump")
	if status != http.StatusOK {
		t.Fatalf("bump 失败: %d", status)
	}

	status, env = postJSON(t, h, "/api/debug/step",
		`{"taskId":`+jsonNumber(startBody.Session.ID)+`}`, "req-stale")
	if status != http.StatusConflict || env.Error == nil || env.Error.Code != "STALE_VERSION" {
		t.Fatalf("版本变化后旧任务应返回 STALE_VERSION: %d %+v", status, env)
	}
}

func TestReplayReturnsClearedFlag(t *testing.T) {
	_, h := newTestServer(t)
	_, env := postJSON(t, h, "/api/debug/start", `{}`, "req-r1")
	data, _ := json.Marshal(env.Data)
	var startBody struct {
		Session struct {
			ID int64 `json:"id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(data, &startBody); err != nil {
		t.Fatal(err)
	}
	body := `{"taskId":` + jsonNumber(startBody.Session.ID) +
		`,"variables":{"amount":300,"vip":false}}`
	status, env := postJSON(t, h, "/api/debug/replay", body, "req-r2")
	if status != http.StatusOK || !env.OK {
		t.Fatalf("replay 失败: %d %+v", status, env)
	}
	raw, _ := json.Marshal(env.Data)
	var replayBody struct {
		HighlightsCleared bool `json:"highlightsCleared"`
	}
	if err := json.Unmarshal(raw, &replayBody); err != nil {
		t.Fatal(err)
	}
	if !replayBody.HighlightsCleared {
		t.Fatal("重放响应必须声明旧高亮已清除")
	}
}

func jsonNumber(id int64) string {
	b, _ := json.Marshal(id)
	return string(b)
}
