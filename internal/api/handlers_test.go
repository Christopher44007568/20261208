package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"blockworkbench/internal/blocks"
)

func newTestHandler() *Handler {
	return &Handler{Store: blocks.NewStore(blocks.Sample())}
}

func TestEnvelopeHasFixedFieldSet(t *testing.T) {
	h := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/blocks", nil)
	rec := httptest.NewRecorder()
	h.GetDocument(rec, req)

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	got := mapKeys(raw)
	want := map[string]bool{"status": true, "data": true, "error": true,
		"errorCode": true, "count": true, "traceId": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("envelope fields = %v, want exact set %v", got, mapKeys(want))
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status code = %d", rec.Code)
	}
}

func TestEmptyAndErrorNeverMix(t *testing.T) {
	h := newTestHandler()

	// Empty result: HTTP 200, status "empty", no error fields.
	req := httptest.NewRequest(http.MethodGet, "/api/blocks?q=nomatch", nil)
	rec := httptest.NewRecorder()
	h.GetDocument(rec, req)
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Status != StatusEmpty || env.Error != "" || env.ErrorCode != "" || env.Count != 0 {
		t.Fatalf("empty result misreported: %+v", env)
	}

	// Service error: status "error" and populated error fields.
	bad, _ := json.Marshal(map[string]string{"blockId": "", "targetId": ""})
	req = httptest.NewRequest(http.MethodPost, "/api/blocks/move", bytes.NewReader(bad))
	rec = httptest.NewRecorder()
	h.MoveBlock(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Status != StatusError || env.Error == "" || env.ErrorCode == "" {
		t.Fatalf("error result misreported: %+v", env)
	}
	if rec.Code < 400 {
		t.Fatalf("error must use 4xx/5xx, got %d", rec.Code)
	}
}

func TestConvertReportsNotCompleted(t *testing.T) {
	h := newTestHandler()
	body, _ := json.Marshal(map[string]interface{}{
		"ids":    []string{"b2", "missing"},
		"toType": "quote",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/blocks/convert", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.ConvertBlocks(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("partial completion should be 200, got %d body %s", rec.Code, rec.Body.String())
	}
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	var payload struct {
		CompletedIDs []string              `json:"completedIds"`
		NotCompleted []blocks.NotCompleted `json:"notCompleted"`
	}
	data, _ := json.Marshal(env.Data)
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.CompletedIDs) != 1 || payload.CompletedIDs[0] != "b2" {
		t.Fatalf("completed = %v", payload.CompletedIDs)
	}
	if len(payload.NotCompleted) != 1 || payload.NotCompleted[0].ID != "missing" {
		t.Fatalf("notCompleted must name unfinished block: %+v", payload.NotCompleted)
	}
}

func mapKeys[V any](m map[string]V) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}
