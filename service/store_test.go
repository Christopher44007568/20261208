package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func sampleDiagnostic(key string) Diagnostic {
	targetID := "btn-1"
	return Diagnostic{
		AttributionKey:  key,
		PhysicalKey:     "element::btn-1::click::fn:1::bubble",
		TaskID:          "task-1",
		InstanceID:      "inst-1",
		UnloadPhase:     "unmount",
		TargetType:      "element",
		TargetID:        &targetID,
		EventType:       "click",
		ListenerKey:     "fn:1",
		Capture:         false,
		Location:        Location{File: "src/Button.js", Line: 12, Column: 5, Function: "mount", Hash: "abcd1234"},
		Status:          "active",
		OccurrenceCount: 1,
		FirstSeenAt:     "2026-12-08T01:00:00Z",
		LastSeenAt:      "2026-12-08T01:00:00Z",
	}
}

func TestIngestUpsertsByAttributionKey(t *testing.T) {
	store := NewStore("")
	first := store.Ingest(IngestEnvelope{Diagnostics: []Diagnostic{sampleDiagnostic("k1")}})
	if first.Created != 1 || first.Updated != 0 {
		t.Fatalf("expected 1 created, got %+v", first)
	}

	again := sampleDiagnostic("k1")
	again.OccurrenceCount = 3
	second := store.Ingest(IngestEnvelope{Diagnostics: []Diagnostic{again}})
	if second.Created != 0 || second.Updated != 1 {
		t.Fatalf("expected 1 updated, got %+v", second)
	}
	if len(store.List("", "")) != 1 {
		t.Fatalf("duplicate diagnostic accumulated: %d", len(store.List("", "")))
	}
	if store.List("", "")[0].OccurrenceCount != 3 {
		t.Fatal("upsert did not replace record")
	}
}

func TestIngestRejectsMissingFieldsWithoutFabrication(t *testing.T) {
	store := NewStore("")
	broken := sampleDiagnostic("k2")
	broken.EventType = ""
	report := store.Ingest(IngestEnvelope{Diagnostics: []Diagnostic{broken}})
	if report.Rejected != 1 || report.Upserted != 0 {
		t.Fatalf("expected rejection, got %+v", report)
	}
	if len(store.List("", "")) != 0 {
		t.Fatal("invalid record was stored")
	}
	if len(store.invalid) != 1 {
		t.Fatalf("invalid queue size = %d", len(store.invalid))
	}

	unknownStatus := sampleDiagnostic("k3")
	unknownStatus.Status = "made-up"
	if err := validateDiagnostic(unknownStatus); err == nil {
		t.Fatal("expected status validation error")
	}
}

func TestRecoverableQueueAndStaleIsolation(t *testing.T) {
	store := NewStore("")
	store.EnqueueRecoverable(RecoverableItem{
		Record: map[string]any{"taskId": "task-9"},
		Reason: "task has not been registered",
		Code:   "AUDIT_DEPENDENCY_MISSING",
	}, "recoverable")
	store.EnqueueRecoverable(RecoverableItem{
		Record: map[string]any{"workerId": "w1"},
		Reason: "event belongs to a terminated worker epoch",
		Code:   "AUDIT_DEPENDENCY_MISSING",
	}, "stale")

	status := store.QueueStatus()
	if status.Recoverable != 1 || status.Stale != 1 {
		t.Fatalf("unexpected queue status: %+v", status)
	}
	if len(store.Queue("stale")) != 1 {
		t.Fatal("stale events should be kept separate from recoverable")
	}
}

func TestSnapshotPersistenceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot.json")
	store := NewStore(path)
	store.Ingest(IngestEnvelope{Diagnostics: []Diagnostic{sampleDiagnostic("k4")}})

	reloaded := NewStore(path)
	items := reloaded.List("", "")
	if len(items) != 1 || items[0].AttributionKey != "k4" {
		t.Fatalf("snapshot reload failed: %+v", items)
	}
}

func TestHTTPIngestAndDiagnostics(t *testing.T) {
	handlers := &Handlers{Store: NewStore("")}
	server := httptest.NewServer(handlers.Routes())
	defer server.Close()

	envelope := IngestEnvelope{SchemaVersion: schemaVersion,
		Diagnostics: []Diagnostic{sampleDiagnostic("k5")}}
	raw, _ := json.Marshal(envelope)
	response, err := http.Post(server.URL+"/ingest", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("ingest status = %d", response.StatusCode)
	}
	var report IngestReport
	if json.NewDecoder(response.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report.Upserted != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}

	diagnosticsResponse, err := http.Get(server.URL + "/diagnostics?status=active")
	if err != nil {
		t.Fatal(err)
	}
	var listed struct {
		Count       int          `json:"count"`
		Diagnostics []Diagnostic `json:"diagnostics"`
	}
	if json.NewDecoder(diagnosticsResponse.Body).Decode(&listed); err != nil {
		t.Fatal(err)
	}
	if listed.Count != 1 || listed.Diagnostics[0].AttributionKey != "k5" {
		t.Fatalf("unexpected listing: %+v", listed)
	}

	badResponse, err := http.Post(server.URL+"/ingest", "application/json",
		bytes.NewReader([]byte("{not-json")))
	if err != nil {
		t.Fatal(err)
	}
	if badResponse.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed payload status = %d", badResponse.StatusCode)
	}
}
