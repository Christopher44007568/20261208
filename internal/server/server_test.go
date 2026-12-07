package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"snapshotcomparator/internal/snapshot"
)

func newTestServer(t *testing.T) (*snapshot.Store, http.Handler, string) {
	t.Helper()
	dir := t.TempDir()
	store, err := snapshot.NewStore(dir)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	webFS := fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html>")},
	}
	return store, New(store, webFS), dir
}

func TestCreateMarksSnapshotVersion(t *testing.T) {
	_, handler, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/snapshots",
		strings.NewReader(`{"name":"s1","entities":[{"id":"a","fields":{"v":1}}]}`))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Snapshot-Version") == "" {
		t.Fatal("X-Snapshot-Version header missing on create")
	}
	if rec.Header().Get("X-Response-Version") == "" {
		t.Fatal("X-Response-Version header missing on create")
	}
}

func TestDiffEndpointClassifiesByStableID(t *testing.T) {
	store, handler, _ := newTestServer(t)

	if _, _, err := store.Save("base", []snapshot.Entity{
		snapshot.Entity{ID: "a", Fields: map[string]any{"v": 1}},
		snapshot.Entity{ID: "b", Fields: map[string]any{"v": 2}},
	}); err != nil {
		t.Fatalf("seed base: %v", err)
	}
	if _, _, err := store.Save("head", []snapshot.Entity{
		snapshot.Entity{ID: "b", Fields: map[string]any{"v": 2}},
		snapshot.Entity{ID: "a", Fields: map[string]any{"v": 1}},
	}); err != nil {
		t.Fatalf("seed head: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/diff?base=base&head=head", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	versions := rec.Header().Get("X-Snapshot-Version")
	if !strings.Contains(versions, ",") {
		t.Fatalf("diff should echo both snapshot versions, got %q", versions)
	}

	var diff snapshot.Diff
	if err := json.Unmarshal(rec.Body.Bytes(), &diff); err != nil {
		t.Fatalf("decode diff: %v", err)
	}
	if diff.Added != 0 || diff.Deleted != 0 || diff.Changed != 0 || diff.Moved != 2 {
		t.Fatalf("reorder misclassified: %+v", diff)
	}
}

func TestCorruptSnapshotReturnsExplicitError(t *testing.T) {
	store, handler, dir := newTestServer(t)
	if _, _, err := store.Save("broken", []snapshot.Entity{
		snapshot.Entity{ID: "a", Fields: map[string]any{}},
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	corrupt := filepath.Join(dir, "broken.snapshot.json")
	if err := os.WriteFile(corrupt, []byte("{broken"), 0o644); err != nil {
		t.Fatalf("corrupt: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/snapshots/broken", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	var body struct {
		Error   string `json:"error"`
		Corrupt bool   `json:"corrupt"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if !body.Corrupt {
		t.Fatalf("corrupt flag missing: %+v", body)
	}
}

func TestStaticIndexServed(t *testing.T) {
	_, handler, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "doctype") {
		t.Fatalf("static index not served: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
