package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cqlab/internal/proxy"
	"cqlab/internal/staging"
)

func newServer(t *testing.T) http.Handler {
	t.Helper()
	store, err := staging.NewStore(filepathTemp(t))
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{
		Proxy:   proxy.New(time.Millisecond, 10*time.Millisecond),
		Staging: store,
	}
	return h.Routes()
}

func do(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body != nil {
		data, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, bytes.NewReader(data))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestProxyModeAndUpstreamFlow(t *testing.T) {
	h := newServer(t)

	rec := do(t, h, http.MethodPost, "/api/proxy/mode", map[string]string{"mode": proxy.ModeOffline})
	if rec.Code != http.StatusOK {
		t.Fatalf("mode switch status = %d", rec.Code)
	}

	up := do(t, h, http.MethodGet, "/api/upstream/orders", nil)
	if up.Code != http.StatusServiceUnavailable {
		t.Fatalf("upstream status = %d, want 503", up.Code)
	}

	metrics := do(t, h, http.MethodGet, "/api/proxy/metrics", nil)
	if metrics.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", metrics.Code)
	}
	var m map[string]any
	if err := json.Unmarshal(metrics.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["total"].(float64) != 1 {
		t.Fatalf("metrics total = %v, want 1", m["total"])
	}
}

func TestStagingLifecycleOverHTTP(t *testing.T) {
	h := newServer(t)

	created := do(t, h, http.MethodPost, "/api/staging",
		map[string]any{"taskId": "tk-1", "sourceId": "so-1", "payload": map[string]any{"selected": "row-2"}})
	if created.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", created.Code, created.Body.String())
	}

	del := do(t, h, http.MethodPost, "/api/sources/so-1/deleted", nil)
	if del.Code != http.StatusOK {
		t.Fatalf("source-deleted status = %d", del.Code)
	}

	get := do(t, h, http.MethodGet, "/api/staging/tk-1", nil)
	if get.Code != http.StatusOK {
		t.Fatalf("get status = %d", get.Code)
	}
	var rec map[string]any
	if err := json.Unmarshal(get.Body.Bytes(), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["status"] != staging.StatusOrphaned {
		t.Fatalf("status = %v, want orphaned", rec["status"])
	}

	resume := do(t, h, http.MethodPost, "/api/staging/tk-1/resume", nil)
	if resume.Code != http.StatusOK || decode(t, resume)["status"] != staging.StatusResumed {
		t.Fatalf("resume failed: %d %s", resume.Code, resume.Body.String())
	}

	patch := do(t, h, http.MethodPatch, "/api/staging/tk-1", map[string]any{"view": "cards"})
	if patch.Code != http.StatusOK {
		t.Fatalf("patch status = %d", patch.Code)
	}
	updated := decode(t, patch)
	payload := updated["payload"].(map[string]any)
	if payload["selected"] != "row-2" || payload["view"] != "cards" {
		t.Fatalf("payload merge wrong: %v", payload)
	}

	submit := do(t, h, http.MethodPost, "/api/staging/tk-1/submit", nil)
	if submit.Code != http.StatusOK || decode(t, submit)["status"] != staging.StatusSubmitted {
		t.Fatal("submit failed")
	}

	list := do(t, h, http.MethodGet, "/api/staging", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d", list.Code)
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}
