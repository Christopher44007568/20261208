package mockapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestMock(t *testing.T) (*Store, *httptest.Server) {
	t.Helper()
	store := NewStore()
	server := httptest.NewServer(NewHandler(store))
	t.Cleanup(server.Close)
	return store, server
}

func doJSON(t *testing.T, method, url string, body any, headers map[string]string) (int, map[string]any, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = strings.NewReader(string(raw))
	}
	req, _ := http.NewRequest(method, url, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request %s %s failed: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	return resp.StatusCode, parsed, raw
}

func TestMockRecordsRequestSourceAndServesMeta(t *testing.T) {
	store, server := newTestMock(t)

	status, meta, _ := doJSON(t, http.MethodGet, server.URL+"/mockapi/links/link-pack-zip/meta",
		nil, map[string]string{
			HeaderRequestSource:  "unit-test:meta",
			HeaderBrowserReferer: "http://127.0.0.1:8080/",
		})
	if status != http.StatusOK {
		t.Fatalf("meta status = %d", status)
	}
	if meta["domain"] != "cdn.files-example.com" {
		t.Fatalf("unexpected domain: %v", meta["domain"])
	}
	chain, _ := meta["sourceChain"].([]any)
	if len(chain) != 3 {
		t.Fatalf("source chain should have 3 hops, got %d", len(chain))
	}

	records := store.Requests()
	var found *RequestRecord
	for i := range records {
		if records[i].Source == "unit-test:meta" && records[i].LinkID == "link-pack-zip" {
			found = &records[i]
		}
	}
	if found == nil {
		t.Fatal("mock must record the request source for the meta call")
	}
	if found.BrowserReferer != "http://127.0.0.1:8080/" {
		t.Fatalf("browser referer not recorded: %+v", found)
	}
	if found.Status != 200 {
		t.Fatalf("recorded status = %d", found.Status)
	}
}

func TestMockErrorScenarioReturnsReason(t *testing.T) {
	_, server := newTestMock(t)

	status, _, _ := doJSON(t, http.MethodPost, server.URL+"/mockapi/scenario",
		map[string]any{"mode": ScenarioFailMeta}, map[string]string{HeaderRequestSource: "test"})
	if status != 200 {
		t.Fatalf("set scenario status = %d", status)
	}
	status, body, _ := doJSON(t, http.MethodGet, server.URL+"/mockapi/links/link-manual-pdf/meta",
		nil, map[string]string{HeaderRequestSource: "test"})
	if status != http.StatusInternalServerError {
		t.Fatalf("fail-meta should return 500, got %d", status)
	}
	errBody, _ := body["error"].(map[string]any)
	if errBody == nil || errBody["code"] != "MOCK_UPSTREAM_ERROR" {
		t.Fatalf("expected structured error envelope, got %v", body)
	}
	reason, _ := errBody["reason"].(string)
	if !strings.Contains(reason, "fail-meta") {
		t.Fatalf("error reason must explain the cause, got %q", reason)
	}
}

func TestMockTokenLifecycleAndRelease(t *testing.T) {
	store, server := newTestMock(t)

	// Stale revision is rejected with an explicit conflict reason.
	status, body, _ := doJSON(t, http.MethodPost, server.URL+"/mockapi/downloads/tokens",
		map[string]any{"linkId": "link-pack-zip", "revision": 99},
		map[string]string{HeaderRequestSource: "test"})
	if status != http.StatusConflict {
		t.Fatalf("stale revision mint should be 409, got %d", status)
	}
	if errBody, _ := body["error"].(map[string]any); errBody["code"] != "VERSION_CONFLICT" {
		t.Fatalf("expected VERSION_CONFLICT, got %v", body)
	}

	status, created, _ := doJSON(t, http.MethodPost, server.URL+"/mockapi/downloads/tokens",
		map[string]any{"linkId": "link-pack-zip", "revision": 1},
		map[string]string{HeaderRequestSource: "test"})
	if status != http.StatusCreated {
		t.Fatalf("mint status = %d", status)
	}
	token, _ := created["token"].(map[string]any)
	tokenID, _ := token["id"].(string)
	tokenURL, _ := token["url"].(string)
	size := int64(token["snapshot"].(map[string]any)["sizeBytes"].(float64))

	resp, err := http.Get(server.URL + tokenURL)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || int64(len(payload)) != size {
		t.Fatalf("token content status=%d bytes=%d want %d", resp.StatusCode, len(payload), size)
	}
	if resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("content type = %q", resp.Header.Get("Content-Type"))
	}

	status, _, _ = doJSON(t, http.MethodPost, server.URL+"/mockapi/tokens/"+tokenID+"/release",
		map[string]any{"reason": "unit test cancel"}, map[string]string{HeaderRequestSource: "test"})
	if status != 200 {
		t.Fatalf("release status = %d", status)
	}

	resp, err = http.Get(server.URL + tokenURL)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("released token must return 410, got %d", resp.StatusCode)
	}
	var envelope map[string]any
	_ = json.Unmarshal(raw, &envelope)
	errBody, _ := envelope["error"].(map[string]any)
	if errBody["code"] != "TEMP_ADDRESS_UNAVAILABLE" {
		t.Fatalf("released token must use TEMP_ADDRESS_UNAVAILABLE: %s", raw)
	}
	if !strings.Contains(errBody["message"].(string), "释放") ||
		!strings.Contains(errBody["reason"].(string), "unit test cancel") {
		t.Fatalf("released token error must explain release cause: %s", raw)
	}

	if tokenCopy, ok := store.TokenByID(tokenID); !ok || !tokenCopy.Released {
		t.Fatal("store must mark token released")
	}
}

func TestMockSourceChangedBumpsRevision(t *testing.T) {
	_, server := newTestMock(t)
	doJSON(t, http.MethodPost, server.URL+"/mockapi/scenario",
		map[string]any{"mode": ScenarioSourceChanged, "targetLinkId": "link-pack-zip"},
		map[string]string{HeaderRequestSource: "test"})
	_, meta, _ := doJSON(t, http.MethodGet, server.URL+"/mockapi/links/link-pack-zip/meta",
		nil, map[string]string{HeaderRequestSource: "test"})
	if int64(meta["revision"].(float64)) != 2 {
		t.Fatalf("changed snapshot revision = %v", meta["revision"])
	}
	chain := meta["sourceChain"].([]any)
	first := chain[0].(map[string]any)
	if first["domain"] != "mirror.resources-example.org" {
		t.Fatalf("source chain should reflect changed entry, got %v", first)
	}
}
