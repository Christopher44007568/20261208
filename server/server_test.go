package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
)

// camelKeyed 把 Go map/struct 的大写开头 JSON 键转成后端约定的 camelCase。
func camelKeyed(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			converted := key
			if len(key) > 0 && key[0] >= 'A' && key[0] <= 'Z' {
				converted = string(key[0]+32) + key[1:]
			}
			out[converted] = camelKeyed(item)
		}
		return out
	case []map[string]any:
		out := make([]any, len(typed))
		for idx, item := range typed {
			out[idx] = camelKeyed(item)
		}
		return out
	case []map[string]string:
		out := make([]any, len(typed))
		for idx, item := range typed {
			converted := map[string]any{}
			for key, val := range item {
				newKey := key
				if len(key) > 0 && key[0] >= 'A' && key[0] <= 'Z' {
					newKey = string(key[0]+32) + key[1:]
				}
				converted[newKey] = val
			}
			out[idx] = converted
		}
		return out
	case []string:
		return typed
	default:
		rv := reflect.ValueOf(value)
		if rv.Kind() == reflect.Struct {
			raw, _ := json.Marshal(value)
			var decoded map[string]any
			_ = json.Unmarshal(raw, &decoded)
			return decoded
		}
		return value
	}
}

func newTestApp(t *testing.T) (http.Handler, *Store) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "runtime")
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	mux := http.NewServeMux()
	NewApp(store).RegisterRoutes(mux)
	return mux, store
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(camelKeyed(body))
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var decoded map[string]any
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	}
	return rec.Code, decoded
}

func loadScenario(t *testing.T, h http.Handler, key string) map[string]any {
	t.Helper()
	status, body := doJSON(t, h, http.MethodGet, "/api/scenarios/"+key+"/records", nil)
	if status != http.StatusOK {
		t.Fatalf("getRecords status=%d body=%v", status, body)
	}
	return body
}

func firstAnomalyID(t *testing.T, sc map[string]any) string {
	t.Helper()
	records := sc["records"].([]any)
	rec := records[0].(map[string]any)
	anomalies := rec["anomalies"].([]any)
	return anomalies[0].(map[string]any)["id"].(string)
}

func TestSuggestTimeoutThenRetrySucceeds(t *testing.T) {
	h, _ := newTestApp(t)
	sc := loadScenario(t, h, "orders")
	anomalyID := firstAnomalyID(t, sc)

	status, body := doJSON(t, h, http.MethodPost, "/api/scenarios/orders/suggest",
		map[string]string{"anomalyId": anomalyID})
	if status != http.StatusGatewayTimeout || body["code"] != "UPSTREAM_TIMEOUT" {
		t.Fatalf("首次调用应超时, got status=%d body=%v", status, body)
	}

	status, body = doJSON(t, h, http.MethodPost, "/api/scenarios/orders/suggest",
		map[string]string{"anomalyId": anomalyID})
	if status != http.StatusOK {
		t.Fatalf("重试应成功, got status=%d body=%v", status, body)
	}
	suggestion := body["suggestion"].(map[string]any)
	if suggestion["suggestedValue"] != "北京 云图科技" {
		t.Fatalf("建议值应为 trim 后的客户名, got %v", suggestion["suggestedValue"])
	}
	if suggestion["fieldVersion"].(float64) != 1 {
		t.Fatalf("建议应绑定字段版本 1, got %v", suggestion["fieldVersion"])
	}
}

func TestApplyOnlyTouchesSelectedItems(t *testing.T) {
	h, _ := newTestApp(t)
	sc := loadScenario(t, h, "orders")
	records := sc["records"].([]any)
	first := records[0].(map[string]any)
	anomalies := first["anomalies"].([]any)
	selected := anomalies[0].(map[string]any)["id"].(string)
	other := anomalies[1].(map[string]any)["id"].(string)

	status, body := doJSON(t, h, http.MethodPost, "/api/scenarios/orders/apply", map[string]any{
		"items": []map[string]string{{"anomalyId": selected}},
	})
	if status != http.StatusOK {
		t.Fatalf("apply status=%d body=%v", status, body)
	}
	results := body["results"].([]any)
	if len(results) != 1 || !results[0].(map[string]any)["ok"].(bool) {
		t.Fatalf("应只返回并处理 1 个选中项, got %v", results)
	}

	sc = loadScenario(t, h, "orders")
	first = sc["records"].([]any)[0].(map[string]any)
	anomalies = first["anomalies"].([]any)
	statuses := map[string]string{}
	for _, item := range anomalies {
		an := item.(map[string]any)
		statuses[an["id"].(string)] = an["status"].(string)
	}
	if statuses[selected] != "repaired" {
		t.Fatalf("选中项应已修复, got %v", statuses)
	}
	if statuses[other] != "open" {
		t.Fatalf("未选中项必须保持 open, got %v", statuses[other])
	}
	customer := first["fields"].(map[string]any)["customer"].(map[string]any)
	if customer["value"] != "北京 云图科技" || customer["version"].(float64) != 2 {
		t.Fatalf("选中字段应产生新版本, got %v", customer)
	}
}

func TestRollbackRestoresPreviousValue(t *testing.T) {
	h, _ := newTestApp(t)
	sc := loadScenario(t, h, "orders")
	anomalyID := firstAnomalyID(t, sc)

	doJSON(t, h, http.MethodPost, "/api/scenarios/orders/suggest", map[string]string{"anomalyId": anomalyID})
	doJSON(t, h, http.MethodPost, "/api/scenarios/orders/suggest", map[string]string{"anomalyId": anomalyID})
	if status, body := doJSON(t, h, http.MethodPost, "/api/scenarios/orders/apply", map[string]any{
		"items": []map[string]string{{"anomalyId": anomalyID}},
	}); status != http.StatusOK {
		t.Fatalf("apply failed: %v", body)
	}

	status, _ := doJSON(t, h, http.MethodPost, "/api/scenarios/orders/rollback",
		map[string]string{"anomalyId": anomalyID})
	if status != http.StatusNoContent {
		t.Fatalf("rollback status=%d", status)
	}
	sc = loadScenario(t, h, "orders")
	first := sc["records"].([]any)[0].(map[string]any)
	customer := first["fields"].(map[string]any)["customer"].(map[string]any)
	if customer["value"] != "  北京 云图科技 " {
		t.Fatalf("回退应恢复原值, got %q", customer["value"])
	}
	an := first["anomalies"].([]any)[0].(map[string]any)
	if an["status"] != "open" {
		t.Fatalf("回退后异常应重新打开, got %v", an["status"])
	}
}

func TestManualEditMakesSuggestionStale(t *testing.T) {
	h, _ := newTestApp(t)
	sc := loadScenario(t, h, "orders")
	anomalyID := firstAnomalyID(t, sc)
	doJSON(t, h, http.MethodPost, "/api/scenarios/orders/suggest", map[string]string{"anomalyId": anomalyID})
	doJSON(t, h, http.MethodPost, "/api/scenarios/orders/suggest", map[string]string{"anomalyId": anomalyID})

	status, _ := doJSON(t, h, http.MethodPut,
		"/api/scenarios/orders/records/o-1001/fields/customer",
		map[string]string{"value": "手工改过的名称"})
	if status != http.StatusNoContent {
		t.Fatalf("edit status=%d", status)
	}
	sc = loadScenario(t, h, "orders")
	an := sc["records"].([]any)[0].(map[string]any)["anomalies"].([]any)[0].(map[string]any)
	if !an["suggestion"].(map[string]any)["stale"].(bool) {
		t.Fatal("字段版本变化后建议应标记为过期")
	}
}

func TestApplyFailureAndCancelKeepsEvidence(t *testing.T) {
	h, _ := newTestApp(t)
	sc := loadScenario(t, h, "orders")
	anomalyID := firstAnomalyID(t, sc)
	faults := FaultConfig{FailApplyAnomalyIDs: []string{anomalyID}}
	if status, body := doJSON(t, h, http.MethodPut, "/api/scenarios/orders/faults", faults); status != http.StatusNoContent {
		t.Fatalf("updateFaults: %d %v", status, body)
	}

	status, body := doJSON(t, h, http.MethodPost, "/api/scenarios/orders/apply", map[string]any{
		"items": []map[string]string{{"anomalyId": anomalyID}},
	})
	if status != http.StatusOK {
		t.Fatalf("apply 单项失败仍应 200: %d %v", status, body)
	}
	result := body["results"].([]any)[0].(map[string]any)
	if result["ok"].(bool) || result["errorCode"] != "APPLY_FAILED" {
		t.Fatalf("失败项应返回原因, got %v", result)
	}

	status, _ = doJSON(t, h, http.MethodPost, "/api/scenarios/orders/cancel",
		map[string]string{"anomalyId": anomalyID})
	if status != http.StatusNoContent {
		t.Fatalf("cancel status=%d", status)
	}
	sc = loadScenario(t, h, "orders")
	an := sc["records"].([]any)[0].(map[string]any)["anomalies"].([]any)[0].(map[string]any)
	if an["status"] != "cancelled" || an["failureReason"] == "" {
		t.Fatalf("取消后应保留对象状态与失败原因, got %v", an)
	}
	evidence := sc["evidence"].([]any)
	actions := map[string]bool{}
	for _, item := range evidence {
		actions[item.(map[string]any)["action"].(string)] = true
	}
	if !actions["failed"] || !actions["cancelled"] {
		t.Fatalf("修复依据必须保留 failed/cancelled 记录, got %v", actions)
	}
}

func TestCommitPartialFailureKeepsSuccessAndReasons(t *testing.T) {
	h, _ := newTestApp(t)
	doJSON(t, h, http.MethodPut, "/api/scenarios/orders/faults",
		FaultConfig{FailCommitRecordIDs: []string{"o-1002"}})

	status, body := doJSON(t, h, http.MethodPost, "/api/scenarios/orders/commit", map[string]any{
		"recordIds": []string{"o-1001", "o-1002"},
	})
	if status != http.StatusOK {
		t.Fatalf("commit status=%d body=%v", status, body)
	}
	results := body["results"].([]any)
	if len(results) != 2 {
		t.Fatalf("应逐条返回 2 条结果, got %v", results)
	}
	outcomes := map[string]map[string]any{}
	for _, item := range results {
		entry := item.(map[string]any)
		outcomes[entry["recordId"].(string)] = entry
	}
	if !outcomes["o-1001"]["ok"].(bool) {
		t.Fatal("o-1001 应提交成功并保留")
	}
	if outcomes["o-1002"]["ok"].(bool) || outcomes["o-1002"]["error"] == "" {
		t.Fatalf("o-1002 应失败且保留原因, got %v", outcomes["o-1002"])
	}
	sc := loadScenario(t, h, "orders")
	for _, item := range sc["records"].([]any) {
		rec := item.(map[string]any)
		if rec["id"] == "o-1001" && !rec["submitOk"].(bool) {
			t.Fatal("成功项状态应持久保留")
		}
	}
}

func TestPersistenceSurvivesReloadAndScenariosAreIsolated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "runtime")
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	NewApp(store).RegisterRoutes(mux)
	h := mux
	sc := loadScenario(t, h, "orders")
	anomalyID := firstAnomalyID(t, sc)
	doJSON(t, h, http.MethodPost, "/api/scenarios/orders/suggest", map[string]string{"anomalyId": anomalyID})
	doJSON(t, h, http.MethodPost, "/api/scenarios/orders/suggest", map[string]string{"anomalyId": anomalyID})
	doJSON(t, h, http.MethodPost, "/api/scenarios/orders/apply", map[string]any{
		"items": []map[string]string{{"anomalyId": anomalyID}},
	})

	reloaded, err := NewStore(dir)
	if err != nil {
		t.Fatalf("重新加载存储失败: %v", err)
	}
	mux2 := http.NewServeMux()
	NewApp(reloaded).RegisterRoutes(mux2)
	h2 := mux2
	sc = loadScenario(t, h2, "orders")
	first := sc["records"].([]any)[0].(map[string]any)
	if first["fields"].(map[string]any)["customer"].(map[string]any)["value"] != "北京 云图科技" {
		t.Fatal("刷新/重启后修复值应仍在")
	}
	if len(sc["evidence"].([]any)) == 0 {
		t.Fatal("刷新/重启后修复依据应仍可查看")
	}

	customers := loadScenario(t, h2, "customers")
	custFirst := customers["records"].([]any)[0].(map[string]any)
	phone := custFirst["fields"].(map[string]any)["phone"].(map[string]any)
	if phone["version"].(float64) != 1 {
		t.Fatal("场景之间数据应隔离，客户场景不应被订单场景影响")
	}
}
