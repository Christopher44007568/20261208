package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"auditcanvas/internal/domain"
	"auditcanvas/internal/service"
	"auditcanvas/internal/store"
)

func newTestServer() *httptest.Server {
	svc := service.New(store.New())
	return httptest.NewServer(New(svc).Mux())
}

func doJSON(t *testing.T, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, url, &buf)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestEndToEndFlow(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()

	// 1. 跨入口修改缺少冲突依据 -> 409
	status, body := doJSON(t, http.MethodPut, srv.URL+"/api/relations/r-0001", map[string]any{
		"findingId": "f-0001", "evidenceId": "e-0001",
		"type": "refute", "entry": "workpaper",
	})
	if status != http.StatusConflict {
		t.Fatalf("期望 409，实际 %d body=%v", status, body)
	}

	// 2. 带冲突依据修改成功
	status, _ = doJSON(t, http.MethodPut, srv.URL+"/api/relations/r-0001", map[string]any{
		"findingId": "f-0001", "evidenceId": "e-0001", "type": "refute",
		"entry": "workpaper", "conflictBasis": "底稿 WB-009 相反流水",
	})
	if status != http.StatusOK {
		t.Fatalf("带依据修改应成功，实际 %d", status)
	}

	// 3. 再建支持关系，支持/反驳并存
	status, _ = doJSON(t, http.MethodPost, srv.URL+"/api/relations", map[string]any{
		"findingId": "f-0001", "evidenceId": "e-0001",
		"type": "support", "entry": "canvas",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建支持关系应 201，实际 %d", status)
	}

	// 4. 证据发布新版本，关联结论退回待复核
	status, _ = doJSON(t, http.MethodPost, srv.URL+"/api/evidence/e-0001/versions", map[string]any{
		"content": "审批单 v2", "source": "OA",
	})
	if status != http.StatusOK {
		t.Fatalf("追加版本应 200，实际 %d", status)
	}

	// 5. 旧结论不能自动重新通过 -> 422
	status, _ = doJSON(t, http.MethodPost, srv.URL+"/api/findings/f-0001/approve", nil)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("失效结论通过应 422，实际 %d", status)
	}

	// 6. 测试端点回传带版本标记结果
	status, ingest := doJSON(t, http.MethodPost, srv.URL+"/api/test/results", map[string]any{
		"testRunId": "run-e2e-1", "evidenceId": "e-0001",
		"content": "回传 v3", "source": "go-test", "tag": "local-test-20261208",
		"relations": []map[string]any{
			{"findingId": "f-0001", "type": "support", "note": "自动校验"},
		},
	})
	if status != http.StatusCreated {
		t.Fatalf("测试回传应 201，实际 %d", status)
	}
	rels, _ := ingest["relations"].([]any)
	if len(rels) != 1 {
		t.Fatalf("应回传 1 条关系，实际 %d", len(rels))
	}

	// 7. 版本对比保留独立计算
	status, diff := doJSON(t, http.MethodGet, srv.URL+"/api/evidence/e-0001/diff?from=1&to=2", nil)
	if status != http.StatusOK {
		t.Fatalf("版本对比应 200，实际 %d", status)
	}
	if diff["fromVersion"].(float64) != 1 {
		t.Fatalf("对比结果版本异常: %v", diff["fromVersion"])
	}

	// 8. 删除证据进入待复核
	status, _ = doJSON(t, http.MethodDelete, srv.URL+"/api/evidence/e-0002", nil)
	if status != http.StatusOK {
		t.Fatalf("删除证据应 200，实际 %d", status)
	}

	// 9. 画布快照包含失效关系与待复核项
	status, canvas := doJSON(t, http.MethodGet, srv.URL+"/api/canvas", nil)
	if status != http.StatusOK {
		t.Fatalf("画布应 200，实际 %d", status)
	}
	var hasInvalid, hasReview bool
	for _, r := range canvas["relations"].([]any) {
		rm := r.(map[string]any)
		if rm["type"] == string(domain.RelationInvalid) {
			hasInvalid = true
		}
	}
	for _, rv := range canvas["reviews"].([]any) {
		if rv.(map[string]any)["resolved"] == false {
			hasReview = true
		}
	}
	if !hasInvalid || !hasReview {
		t.Fatalf("画布应包含失效关系与待复核项 invalid=%v review=%v", hasInvalid, hasReview)
	}
}

func TestInvalidRelationTypeRejected(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()
	status, _ := doJSON(t, http.MethodPost, srv.URL+"/api/relations", map[string]any{
		"findingId": "f-0001", "evidenceId": "e-0001",
		"type": "unknown", "entry": "canvas",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("非法关系类型应 400，实际 %d", status)
	}
}
