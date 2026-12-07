package bridge

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer() *httptest.Server {
	return httptest.NewServer(NewMux(nil))
}

func TestHealthAndVersion(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	for _, path := range []string{"/api/health", "/api/version"} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()

		if got := response.Header.Get(versionHeader); got != Version {
			t.Fatalf("%s header version = %q, want %q", path, got, Version)
		}
		var payload map[string]string
		if err := json.Unmarshal(body, &payload); err != nil {
			t.Fatal(err)
		}
		if payload["bridgeVersion"] != Version {
			t.Fatalf("%s body version = %q, want %q", path, payload["bridgeVersion"], Version)
		}
		if payload["service"] != "Office paste content bridge" {
			t.Fatalf("service label wrong: %q", payload["service"])
		}
	}
}

func TestPasteEndpointSanitizesAndVersions(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	requestBody := bytes.NewBufferString(`{
		"html": "<h1>标题</h1><table><tr><td>A</td></tr></table><script>bad()</script>",
		"source": "word"
	}`)
	response, err := http.Post(server.URL+"/api/paste", "application/json", requestBody)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.Header.Get(versionHeader) != Version {
		t.Fatalf("missing version header")
	}
	var payload PasteResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.BridgeVersion != Version {
		t.Fatalf("body version = %q", payload.BridgeVersion)
	}
	if payload.Service != "Office paste content bridge" {
		t.Fatalf("service label = %q", payload.Service)
	}
	if payload.Stats.Tables != 1 || payload.Stats.Headings != 1 {
		t.Fatalf("stats wrong: %+v", payload.Stats)
	}
	full := strings.Builder{}
	for _, chunk := range payload.Chunks {
		full.WriteString(chunk.HTML)
	}
	if strings.Contains(full.String(), "<script") {
		t.Fatalf("script survived bridge: %q", full.String())
	}
}

func TestPasteRejectsOversizedPayload(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	huge := bytes.NewBuffer(make([]byte, maxPasteBytes+1024))
	response, err := http.Post(server.URL+"/api/paste", "application/json", huge)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", response.StatusCode)
	}
}

func TestPasteRejectsGET(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	response, err := http.Get(server.URL + "/api/paste")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", response.StatusCode)
	}
}
