package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestStaticExplorerServedFromWebDir(t *testing.T) {
	p := New()
	srv := httptest.NewServer(p.NewMux("../../web"))
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("index status=%d", resp.StatusCode)
	}
	html, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(html), "分面结果探索") {
		t.Fatal("index.html must be the facet explorer entry")
	}

	for _, asset := range []string{"/styles.css", "/js/api.js", "/js/history.js", "/js/render.js", "/js/app.js"} {
		r, err := http.Get(srv.URL + asset)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		if r.StatusCode != 200 {
			t.Fatalf("asset %s status=%d", asset, r.StatusCode)
		}
	}
}

// TestNoOutboundHTTPClientInSource guards the local-only proxy contract: the
// proxy must produce mock payloads in-process rather than dialing an upstream.
func TestNoOutboundHTTPClientInSource(t *testing.T) {
	dirs := []string{".", "../facet"}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			src := string(raw)
			for _, forbidden := range []string{"http.Client{", "http.Get(", "http.Post(", "http.NewRequest("} {
				if strings.Contains(src, forbidden) {
					t.Fatalf("%s/%s contains outbound call pattern %q", dir, e.Name(), forbidden)
				}
			}
		}
	}
}

func TestExploreConcurrentRequests(t *testing.T) {
	_, srv := newTestServer(t)
	var wg sync.WaitGroup
	statuses := make(chan int, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			url := srv.URL + "/api/explore"
			if i%3 == 0 {
				url += "?c=domain.weather.include"
			} else if i%3 == 1 {
				url += "?c=format.csv.exclude"
			}
			resp, err := http.Get(url)
			if err != nil {
				t.Errorf("request %d: %v", i, err)
				return
			}
			statuses <- resp.StatusCode
			resp.Body.Close()
		}(i)
	}
	wg.Wait()
	close(statuses)
	for code := range statuses {
		if code != http.StatusOK {
			t.Fatalf("concurrent request status=%d", code)
		}
	}
}
