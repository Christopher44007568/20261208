package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"download-intent-confirmer/internal/mockapi"
)

type harness struct {
	t      *testing.T
	server *httptest.Server
	client *http.Client
	store  *mockapi.Store
	base   string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	store := mockapi.NewStore()
	mockClient := mockapi.NewClient("")
	svc := NewService(mockClient, store)
	server := NewServer(svc, "")
	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	mockClient.BaseURL = ts.URL
	return &harness{t: t, server: ts, client: &http.Client{}, store: store, base: ts.URL}
}

func (h *harness) call(method, path, session string, body any) (int, map[string]any) {
	status, parsed, err := h.callRaw(method, path, session, body)
	if err != nil {
		h.t.Fatalf("call %s %s failed: %v", method, path, err)
	}
	return status, parsed
}

func (h *harness) callRaw(method, path, session string, body any) (int, map[string]any, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, h.base+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if session != "" {
		req.Header.Set("X-Session-Id", session)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, nil, err
	}
	parsed := map[string]any{}
	_ = json.Unmarshal(raw, &parsed)
	return resp.StatusCode, parsed, nil
}

func (h *harness) getBytes(path, session string) (int, http.Header, []byte) {
	req, _ := http.NewRequest(http.MethodGet, h.base+path, nil)
	if session != "" {
		req.Header.Set("X-Session-Id", session)
	}
	resp, err := h.client.Do(req)
	if err != nil {
		h.t.Fatalf("GET %s failed: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, raw
}

func asMap(value any) map[string]any {
	result, _ := value.(map[string]any)
	return result
}

func asSlice(value any) []any {
	result, _ := value.([]any)
	return result
}

func asInt64(value any) int64 {
	number, _ := value.(float64)
	return int64(number)
}
