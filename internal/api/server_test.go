package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Christopher44007568/20261208/internal/i18n"
)

func newTestServer(t *testing.T, delay time.Duration) (*Server, *httptest.Server) {
	t.Helper()
	store := i18n.NewStore(i18n.DefaultLocale, i18n.SeedCatalog())
	srv := New(store, delay)
	return srv, httptest.NewServer(srv.Handler())
}

func TestMockLatencyAndHeaders(t *testing.T) {
	_, ts := newTestServer(t, 60*time.Millisecond)
	defer ts.Close()

	start := time.Now()
	res, err := http.Get(ts.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if time.Since(start) < 50*time.Millisecond {
		t.Fatal("mock delay was not applied")
	}
	if res.Header.Get("X-Version") != "1" || res.Header.Get("ETag") == "" {
		t.Fatalf("missing version headers: %+v", res.Header)
	}
}

func TestConditionalGetReturns304(t *testing.T) {
	_, ts := newTestServer(t, 0)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	etag := res.Header.Get("ETag")
	res.Body.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/state", nil)
	req.Header.Set("If-None-Match", etag)
	res2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", res2.StatusCode)
	}
}

func TestExplainEndpointEmptyStringSkipped(t *testing.T) {
	_, ts := newTestServer(t, 0)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/api/explain?key=login.button&locale=zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var exp i18n.Explanation
	if err := json.NewDecoder(res.Body).Decode(&exp); err != nil {
		t.Fatal(err)
	}
	if !exp.Found || exp.ResolvedLocale != "zh" || exp.Chain[0].Status != i18n.StatusEmpty {
		t.Fatalf("unexpected explanation: %+v", exp)
	}
}

func TestPatchIncrementalWithoutFullRefresh(t *testing.T) {
	_, ts := newTestServer(t, 0)
	defer ts.Close()

	// Prime the full-list cache once.
	if res, err := http.Get(ts.URL + "/api/explain?locale=zh-CN"); err != nil {
		t.Fatal(err)
	} else {
		res.Body.Close()
	}

	body := `{"locale":"zh-CN","key":"greeting","value":null}`
	res, err := http.Post(ts.URL+"/api/patch?locale=zh-CN", "application/json", stringReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	var resp struct {
		Patch i18n.PatchResult `json:"patch"`
		Stats i18n.CacheStats  `json:"stats"`
		Row   i18n.Explanation `json:"row"`
	}
	if err := json.NewDecoder(res.Body).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Patch.Deleted {
		t.Fatal("patch should report a deletion")
	}
	if resp.Stats.FullRefreshes != 1 {
		t.Fatalf("deletion must not trigger full refresh: %+v", resp.Stats)
	}
	if resp.Row.ResolvedLocale != "zh" || resp.Row.Value != "你好" {
		t.Fatalf("candidate list should be restored: %+v", resp.Row)
	}
}

func TestDiffEndpoint(t *testing.T) {
	_, ts := newTestServer(t, 0)
	defer ts.Close()

	body := `{"locale":"zh","key":"greeting","value":"再见"}`
	res, err := http.Post(ts.URL+"/api/patch?locale=zh-CN", "application/json", stringReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	diffRes, err := http.Get(ts.URL + "/api/diff?from=1&to=2")
	if err != nil {
		t.Fatal(err)
	}
	defer diffRes.Body.Close()
	var diff i18n.VersionDiff
	if err := json.NewDecoder(diffRes.Body).Decode(&diff); err != nil {
		t.Fatal(err)
	}
	if len(diff.Changes) != 1 || diff.Changes[0].NewValue == nil || *diff.Changes[0].NewValue != "再见" {
		t.Fatalf("unexpected diff: %+v", diff)
	}
}
