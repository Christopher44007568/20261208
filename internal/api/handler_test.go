package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"clipfallback/internal/store"
)

func newTestServer() *httptest.Server {
	handler := &Handler{Store: store.New()}
	return httptest.NewServer(handler.NewMux())
}

func postJSON(t *testing.T, url string, body any) (int, Response) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var envelope Response
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, envelope
}

func TestDraftThenSyncResponseVersions(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	status, draft := postJSON(t, server.URL+"/api/clipboard/draft", contentRequest{ID: "doc-1", Content: "hello"})
	if status != http.StatusOK {
		t.Fatalf("draft status = %d", status)
	}
	if draft.Synced {
		t.Fatal("draft response must not claim synced")
	}
	if draft.Version == 0 {
		t.Fatal("every response must carry a version checkpoint")
	}

	status, synced := postJSON(t, server.URL+"/api/clipboard/sync", contentRequest{ID: "doc-1", Content: "hello"})
	if status != http.StatusOK || !synced.Synced {
		t.Fatalf("sync failed: status=%d body=%+v", status, synced)
	}
	if synced.Version <= draft.Version {
		t.Fatalf("sync version must move forward: draft=%d sync=%d", draft.Version, synced.Version)
	}

	_, replay := postJSON(t, server.URL+"/api/clipboard/sync", contentRequest{ID: "doc-1", Content: "hello"})
	if !replay.Replay {
		t.Fatal("identical repeat sync should be flagged as replay for repeatable tests")
	}
}

func TestWriteEndpointRecordsFormatAndSource(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	status, resp := postJSON(t, server.URL+"/api/clipboard/writes", writeRequest{
		ID:     "doc-1",
		Format: "text/plain",
		Source: "clipboard-api",
	})
	if status != http.StatusCreated {
		t.Fatalf("write status = %d", status)
	}
	if len(resp.WriteLog) != 1 || resp.WriteLog[0].Source != "clipboard-api" {
		t.Fatalf("write log not recorded: %+v", resp.WriteLog)
	}
}

func TestValidationErrorsStillReturnEnvelope(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	status, resp := postJSON(t, server.URL+"/api/clipboard/draft", map[string]string{"id": ""})
	if status != http.StatusBadRequest || resp.Error == "" {
		t.Fatalf("expected validation error envelope, got status=%d body=%+v", status, resp)
	}
}

func TestVersionCheckpointEndpoint(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	_, draft := postJSON(t, server.URL+"/api/clipboard/draft", contentRequest{ID: "doc-1", Content: "a"})

	resp, err := http.Get(server.URL + "/api/clipboard/versions/" + strconv.FormatInt(draft.Version, 10))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	var payload struct {
		Version int64         `json:"version"`
		Entries []store.Entry `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Version != draft.Version || len(payload.Entries) != 1 {
		t.Fatalf("unexpected checkpoint payload: %+v", payload)
	}
}
