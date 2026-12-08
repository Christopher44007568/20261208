package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"download-intent-confirmer/internal/mockapi"
)

// TestServerServesWebUI mounts the real web directory the same way the
// production entrypoint does, guarding the ServeMux route coexistence.
func TestServerServesWebUI(t *testing.T) {
	webDir := "../../web"
	if _, err := os.Stat(webDir + "/index.html"); err != nil {
		t.Skipf("web directory unavailable from test cwd: %v", err)
	}
	store := mockapi.NewStore()
	mockClient := mockapi.NewClient("")
	svc := NewService(mockClient, store)
	server := NewServer(svc, webDir)
	ts := httptest.NewServer(server.Handler())
	defer ts.Close()
	mockClient.BaseURL = ts.URL

	for _, path := range []string{
		"/", "/styles.css", "/js/api.js", "/js/confirmer.js", "/js/panels.js", "/js/app.js",
	} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s -> %d", path, resp.StatusCode)
		}
		resp.Body.Close()
	}

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(body), "下载链接意图确认器") {
		t.Fatal("index.html must render the confirmer title")
	}
}
