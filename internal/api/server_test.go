package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"svg-sanitizer/internal/storage"
)

func newTestServer(t *testing.T, faulty bool) (*httptest.Server, *storage.FileStore) {
	t.Helper()
	store, err := storage.NewFileStore(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	store.SetFaulty(faulty)
	return httptest.NewServer(NewServer(store).WithPrefix("").Handler()), store
}

func upload(t *testing.T, url, name, svg string) (int, map[string]json.RawMessage) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte(svg))
	mw.Close()

	req, _ := http.NewRequest(http.MethodPost, url+"/sanitize", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env map[string]json.RawMessage
	_ = json.Unmarshal(raw, &env)
	return resp.StatusCode, env
}

func codeOf(env map[string]json.RawMessage) string {
	var c string
	_ = json.Unmarshal(env["code"], &c)
	return c
}

func recordField(env map[string]json.RawMessage, field string) string {
	var rec map[string]string
	_ = json.Unmarshal(env["record"], &rec)
	return rec[field]
}

const dangerousSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 80 80">
<foreignObject width="40" height="40">
  <div xmlns="http://www.w3.org/1999/xhtml" onclick="x()">
    <script>alert(1)</script>
    <a href="https://evil.test">link</a>
  </div>
</foreignObject></svg>`

func TestSanitizeLifecycle(t *testing.T) {
	srv, _ := newTestServer(t, false)
	defer srv.Close()

	status, env := upload(t, srv.URL, "pic.svg", dangerousSVG)
	if status != http.StatusCreated || codeOf(env) != "pending_confirmation" {
		t.Fatalf("status=%d code=%s", status, codeOf(env))
	}
	if recordField(env, "status") != string(storage.StatusSanitized) {
		t.Fatalf("record must stay pending confirmation, got %s", recordField(env, "status"))
	}
	id := recordField(env, "id")

	// Cleaning is not marked successful before user confirmation.
	resp, _ := http.Get(srv.URL + "/records/" + id)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get record: %d", resp.StatusCode)
	}
	var got envelope
	json.NewDecoder(resp.Body).Decode(&got)
	resp.Body.Close()
	view, _ := json.Marshal(got.Record)
	if !strings.Contains(string(view), string(storage.StatusSanitized)) {
		t.Fatalf("expected pending status in fetched record: %s", view)
	}

	// Cleaned file is available and contains no dangerous content.
	resp, _ = http.Get(srv.URL + "/data/clean/" + id)
	clean, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clean file: %d", resp.StatusCode)
	}
	for _, bad := range []string{"onclick", "alert(1)", "evil.test", "<script"} {
		if strings.Contains(string(clean), bad) {
			t.Errorf("cleaned SVG still contains %q", bad)
		}
	}

	// Confirmation moves the record to confirmed (= cleaning success).
	post := func(path string) int {
		r, err := http.Post(srv.URL+path, "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if code := post("/records/" + id + "/confirm"); code != http.StatusOK {
		t.Fatalf("confirm: %d", code)
	}
	resp, _ = http.Get(srv.URL + "/records/" + id)
	json.NewDecoder(resp.Body).Decode(&got)
	resp.Body.Close()
	view, _ = json.Marshal(got.Record)
	if !strings.Contains(string(view), string(storage.StatusConfirmed)) {
		t.Fatalf("after confirm record must be confirmed: %s", view)
	}

	// Cancel returns the canvas to placeholder state.
	if code := post("/records/" + id + "/cancel"); code != http.StatusOK {
		t.Fatalf("cancel: %d", code)
	}
}

func TestRejectedUpload(t *testing.T) {
	srv, _ := newTestServer(t, false)
	defer srv.Close()
	status, env := upload(t, srv.URL, "bad.svg", `<svg xmlns="http://www.w3.org/2000/svg"><rect></svg>`)
	if status != http.StatusUnprocessableEntity || codeOf(env) != "rejected" {
		t.Fatalf("status=%d code=%s", status, codeOf(env))
	}
	var rec map[string]any
	json.Unmarshal(env["record"], &rec)
	if rec["status"] != string(storage.StatusRejected) || rec["rejectReason"] == "" {
		t.Fatalf("rejected record mismatch: %v", rec)
	}
}

func TestSameNameDifferentContentCreatesNewVersion(t *testing.T) {
	srv, _ := newTestServer(t, false)
	defer srv.Close()
	_, env1 := upload(t, srv.URL, "same.svg",
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 5 5"><rect width="1"/></svg>`)
	_, env2 := upload(t, srv.URL, "same.svg",
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 6 6"><rect width="2"/></svg>`)
	id1, id2 := recordField(env1, "id"), recordField(env2, "id")
	if id1 == "" || id1 == id2 {
		t.Fatalf("same name/different content must yield distinct ids: %q vs %q", id1, id2)
	}

	// Re-uploading identical bytes returns the same record (already_exists).
	_, env3 := upload(t, srv.URL, "same.svg",
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 5 5"><rect width="1"/></svg>`)
	if codeOf(env3) != "already_exists" || recordField(env3, "id") != id1 {
		t.Fatalf("identical re-upload must resolve to existing record: %s", codeOf(env3))
	}
}

func TestNotFoundVersusServiceFault(t *testing.T) {
	srv, store := newTestServer(t, false)
	defer srv.Close()

	resp, _ := http.Get(srv.URL + "/records/nope")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing record must be 404, got %d", resp.StatusCode)
	}
	var env envelope
	json.NewDecoder(resp.Body).Decode(&env)
	resp.Body.Close()
	if env.Code != "not_found" {
		t.Fatalf("code=%s", env.Code)
	}

	store.SetFaulty(true)
	resp, _ = http.Get(srv.URL + "/records/nope")
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("backend fault must be 500, got %d", resp.StatusCode)
	}
	json.NewDecoder(resp.Body).Decode(&env)
	resp.Body.Close()
	if env.Code != "service_fault" {
		t.Fatalf("code=%s, want service_fault", env.Code)
	}
}

func TestRawAndCleanServing(t *testing.T) {
	srv, _ := newTestServer(t, false)
	defer srv.Close()
	_, env := upload(t, srv.URL, "p.svg", dangerousSVG)
	id := recordField(env, "id")

	resp, _ := http.Get(srv.URL + "/data/raw/" + id)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("raw: %d", resp.StatusCode)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment") {
		t.Errorf("raw must be served as attachment, got %q", cd)
	}
	resp.Body.Close()

	resp, _ = http.Get(srv.URL + "/data/clean/" + id)
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Errorf("clean content type = %q", ct)
	}
	resp.Body.Close()
}
