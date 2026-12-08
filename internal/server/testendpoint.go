package server

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"cspreplay/internal/versioncmp"
)

// TestEndpointVersion is the version marker stamped by the Go-provided local
// test endpoint. The replay flow never contacts real external hosts; this
// endpoint is the only versioned probe surface used in local testing.
const TestEndpointVersion = "test-endpoint-v3"

// TestEndpointVersions are the markers the endpoint can compare against.
var TestEndpointVersions = []string{"test-endpoint-v1", "test-endpoint-v2", "test-endpoint-v3"}

type testVersionResponse struct {
	Endpoint       string   `json:"endpoint"`
	Version        string   `json:"version"`
	VersionNumber  int      `json:"versionNumber"`
	MarkerHeader   string   `json:"markerHeader"`
	Supported      []string `json:"supportedVersions"`
	Service        string   `json:"service"`
	ServerTime     string   `json:"serverTime"`
	ComparisonHint string   `json:"comparisonHint"`
}

func (srv *Server) handleTestVersion(w http.ResponseWriter, r *http.Request) {
	mark := TestEndpointVersion
	// Allow local test harnesses to pin a supported marker for a scenario.
	if want := strings.TrimSpace(r.URL.Query().Get("version")); want != "" {
		if isSupportedMarker(want) {
			mark = want
		}
	}
	num := versioncmp.Numbers(mark)
	vnum := 0
	if len(num) > 0 {
		vnum = num[len(num)-1]
	}
	w.Header().Set("X-CSP-Test-Version", mark)
	w.Header().Set("X-CSP-Test-Version-Number", itoa(vnum))
	writeJSON(w, http.StatusOK, testVersionResponse{
		Endpoint:       "csp-replay-go-test-endpoint",
		Version:        mark,
		VersionNumber:  vnum,
		MarkerHeader:   "X-CSP-Test-Version",
		Supported:      append([]string(nil), TestEndpointVersions...),
		Service:        "csp-replayer",
		ServerTime:     time.Now().UTC().Format(timestampLayout),
		ComparisonHint: "使用 /api/test/version/compare?a=...&b=... 比较版本",
	})
}

func (srv *Server) handleTestVersionCompare(w http.ResponseWriter, r *http.Request) {
	a := strings.TrimSpace(r.URL.Query().Get("a"))
	b := strings.TrimSpace(r.URL.Query().Get("b"))
	if a == "" || b == "" {
		writeError(w, http.StatusBadRequest, "缺少参数 a 或 b，例如 /api/test/version/compare?a=test-endpoint-v1&b=test-endpoint-v3")
		return
	}
	res := versioncmp.BuildCompare(a, b)
	w.Header().Set("X-CSP-Version-Compare", res.Relation)
	writeJSON(w, http.StatusOK, res)
}

// testProbeResponse is the canned local resource response. It carries the same
// version marker as the version endpoint so replay tests can assert which
// response version a run observed.
type testProbeResponse struct {
	OK        bool   `json:"ok"`
	Resource  string `json:"resource"`
	Source    string `json:"source"`
	Version   string `json:"version"`
	Marker    string `json:"marker"`
	BodyKind  string `json:"bodyKind"`
	Bytes     int    `json:"bytes"`
	ProbedAt  string `json:"probedAt"`
	LocalOnly bool   `json:"localOnly"`
}

func (srv *Server) handleTestProbe(w http.ResponseWriter, r *http.Request) {
	resource := strings.TrimSpace(r.URL.Query().Get("resource"))
	if resource == "" {
		resource = "fixture/script.js"
	}
	if !isLocalResourceRef(resource) {
		writeError(w, http.StatusForbidden, "测试探测仅允许本地端点资源，拒绝外部地址: "+resource)
		return
	}
	body := []byte("/* csp-replay local test fixture: " + resource + " */\n")
	mark := TestEndpointVersion
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("X-CSP-Test-Version", mark)
	w.Header().Set("X-CSP-Test-Version-Number", "3")
	w.Header().Set("X-CSP-Local-Probe", "1")
	writeJSON(w, http.StatusOK, testProbeResponse{
		OK: true, Resource: resource, Source: "go-test-endpoint",
		Version: mark, Marker: "X-CSP-Test-Version: " + mark,
		BodyKind: "javascript", Bytes: len(body),
		ProbedAt: time.Now().UTC().Format(timestampLayout), LocalOnly: true,
	})
}

// isLocalResourceRef accepts bare fixture names or loopback HTTP(S) URLs.
// It is the enforcement point that keeps replay probing away from the real
// external hosts named in imported violation reports.
func isLocalResourceRef(ref string) bool {
	if ref == "" {
		return false
	}
	if !strings.Contains(ref, "://") {
		// Bare fixture key, e.g. "script.js" or "fixture/tracker.js".
		return !strings.HasPrefix(ref, "//")
	}
	u, err := url.Parse(ref)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "::1" || host == "localhost"
}

func isSupportedMarker(v string) bool {
	for _, s := range TestEndpointVersions {
		if s == v {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
