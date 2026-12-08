package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"facetexplorer/internal/facet"
)

type exploreResponse struct {
	OK          bool                 `json:"ok"`
	RequestID   string               `json:"requestId"`
	Sequence    uint64               `json:"sequence"`
	Snapshot    facet.SnapshotView   `json:"snapshot"`
	Conditions  []facet.Condition    `json:"conditions"`
	ResultCount int                  `json:"resultCount"`
	ResultOrder []string             `json:"resultOrder"`
	Records     []facet.Record       `json:"records"`
	Facets      []facet.FacetView    `json:"facets"`
	ActiveChips []facet.ChipView     `json:"activeChips"`
	SkipAudit   []facet.SkipItemView `json:"skipAudit"`
	Error       *errorBodyView       `json:"error"`
}

type errorBodyView struct {
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Reason    string         `json:"reason"`
	Source    string         `json:"source"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details"`
}

func newTestServer(t *testing.T) (*Proxy, *httptest.Server) {
	t.Helper()
	p := New()
	srv := httptest.NewServer(p.NewMux(""))
	t.Cleanup(srv.Close)
	return p, srv
}

func decodeExplore(t *testing.T, resp *http.Response) exploreResponse {
	t.Helper()
	defer resp.Body.Close()
	var out exploreResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return out
}

func TestHealthzAndRequestMeta(t *testing.T) {
	p, srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("health status=%d", resp.StatusCode)
	}
	body := decodeExplore(t, resp) // health shape differs but decode ignores unknown
	if body.RequestID != "" {
		t.Fatal("healthz does not emit explore meta; got request id")
	}

	r1, err := http.Get(srv.URL + "/api/explore")
	if err != nil {
		t.Fatal(err)
	}
	b1 := decodeExplore(t, r1)
	r2, err := http.Get(srv.URL + "/api/explore")
	if err != nil {
		t.Fatal(err)
	}
	b2 := decodeExplore(t, r2)
	if b1.RequestID == "" || b2.RequestID == "" || b1.RequestID == b2.RequestID {
		t.Fatalf("request ids must be unique per request: %q %q", b1.RequestID, b2.RequestID)
	}
	if b2.Sequence <= b1.Sequence {
		t.Fatalf("sequence must increase: %d then %d", b1.Sequence, b2.Sequence)
	}
	if b1.Snapshot.Digest != p.Snapshot().Digest || b1.Snapshot.ID != facet.SnapshotID {
		t.Fatalf("snapshot identity mismatch: %+v vs %s", b1.Snapshot, p.Snapshot().Digest)
	}
}

func TestDefaultPayloadIsDirectlyRenderable(t *testing.T) {
	_, srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/api/explore")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Header.Get("Content-Type")[:16] != "application/json" {
		t.Fatalf("content-type=%q", resp.Header.Get("Content-Type"))
	}
	b := decodeExplore(t, resp)
	if !b.OK || b.ResultCount != 26 || len(b.Facets) != 6 {
		t.Fatalf("default payload wrong: ok=%v count=%d facets=%d", b.OK, b.ResultCount, len(b.Facets))
	}
	if len(b.ResultOrder) != 26 || b.ResultOrder[0] != "ds-001" || b.ResultOrder[25] != "ds-026" {
		t.Fatalf("default order must be stable snapshot order: %v", b.ResultOrder)
	}
	skipped := 0
	for _, a := range b.SkipAudit {
		if a.Kind == facet.SkipKindPayloadSkipped {
			skipped++
			if a.Reason == "" || a.Source.Name == "" || a.Source.Feed == "" {
				t.Fatalf("skip audit %s/%s lacks reason/source", a.FacetKey, a.Value)
			}
		}
	}
	if skipped != 2 {
		t.Fatalf("expected 2 payload-skipped audit entries, got %d", skipped)
	}

	// Raw contract check: an unavailable option carries render-ready reason+blockers.
	resp2, err := http.Get(srv.URL + "/api/explore?c=domain.weather.include")
	if err != nil {
		t.Fatal(err)
	}
	raw := map[string]any{}
	_ = json.NewDecoder(resp2.Body).Decode(&raw)
	resp2.Body.Close()
	facetsRaw := raw["facets"].([]any)
	var overseas map[string]any
	for _, f := range facetsRaw {
		fm := f.(map[string]any)
		if fm["key"] != "region" {
			continue
		}
		for _, o := range fm["options"].([]any) {
			om := o.(map[string]any)
			if om["value"] == "overseas" {
				overseas = om
			}
		}
	}
	if overseas == nil || overseas["available"].(bool) {
		t.Fatal("overseas must be present and unavailable under weather")
	}
	if overseas["reason"] == "" {
		t.Fatal("unavailable option must include a renderable reason")
	}
	blockers := overseas["blockers"].([]any)
	if len(blockers) != 1 {
		t.Fatalf("expected 1 blocker, got %d", len(blockers))
	}
	blk := blockers[0].(map[string]any)
	if blk["reason"] == "" || blk["source"].(map[string]any)["feed"] == "" {
		t.Fatal("blocker must carry reason and source")
	}
}

func TestGetAndPostConditions(t *testing.T) {
	_, srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/api/explore?c=domain.weather.include&c=format.csv.exclude")
	if err != nil {
		t.Fatal(err)
	}
	b := decodeExplore(t, resp)
	if resp.StatusCode != 200 || !b.OK {
		t.Fatalf("GET conditions failed status=%d", resp.StatusCode)
	}
	if len(b.Conditions) != 2 || len(b.ActiveChips) != 2 {
		t.Fatalf("conditions/chips wrong: %+v", b.Conditions)
	}
	// weather(7) minus csv weather records ds-001, ds-005, ds-025 = 4.
	if b.ResultCount != 4 {
		t.Fatalf("weather+exclude-csv count=%d want 4", b.ResultCount)
	}

	body := `{"conditions":[{"facetKey":"domain","value":"transport","mode":"include"},{"facetKey":"freq","value":"realtime","mode":"include"}]}`
	postResp, err := http.Post(srv.URL+"/api/explore", "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	pb := decodeExplore(t, postResp)
	if postResp.StatusCode != 200 || pb.ResultCount != 2 {
		t.Fatalf("POST conditions status=%d count=%d", postResp.StatusCode, pb.ResultCount)
	}
	if pb.ResultOrder[0] != "ds-010" || pb.ResultOrder[1] != "ds-011" {
		t.Fatalf("POST order wrong: %v", pb.ResultOrder)
	}

	alias, err := http.Get(srv.URL + "/api/payload?c=domain.energy.include")
	if err != nil {
		t.Fatal(err)
	}
	ab := decodeExplore(t, alias)
	if alias.StatusCode != 200 || ab.ResultCount != 0 || len(ab.ActiveChips) != 1 {
		t.Fatalf("/api/payload alias failed: status=%d count=%d chips=%d", alias.StatusCode, ab.ResultCount, len(ab.ActiveChips))
	}
}

func TestExploreErrorReasons(t *testing.T) {
	_, srv := newTestServer(t)
	cases := []struct {
		name       string
		target     string
		method     string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"malformed token", "/api/explore?c=bogus", http.MethodGet, "", 400, "malformed_condition"},
		{"bad mode token", "/api/explore?c=domain.weather.maybe", http.MethodGet, "", 400, "invalid_mode"},
		{"unknown facet", "/api/explore?c=nope.x.include", http.MethodGet, "", 400, "unknown_facet"},
		{"unknown value", "/api/explore?c=domain.tornado.include", http.MethodGet, "", 400, "unknown_facet_value"},
		{"unknown snapshot", "/api/explore?snapshot=ghost", http.MethodGet, "", 404, "unknown_snapshot"},
		{"conflicting post", "/api/explore", http.MethodPost,
			`{"conditions":[{"facetKey":"domain","value":"weather","mode":"include"},{"facetKey":"domain","value":"weather","mode":"exclude"}]}`,
			400, "conflicting_condition"},
		{"invalid json", "/api/explore", http.MethodPost, `{not json`, 400, "invalid_json"},
		{"method not allowed", "/api/explore", http.MethodPut, "", 405, "method_not_allowed"},
		{"fault upstream", "/api/explore?fault=upstream", http.MethodGet, "", 502, "mock_upstream_failure"},
		{"fault timeout", "/api/explore?fault=timeout", http.MethodGet, "", 504, "mock_upstream_timeout"},
		{"fault bad payload", "/api/explore?fault=badpayload", http.MethodGet, "", 502, "mock_upstream_bad_payload"},
		{"fault unknown", "/api/explore?fault=bogus", http.MethodGet, "", 400, "unknown_fault"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var resp *http.Response
			var err error
			if tc.method == http.MethodPost {
				resp, err = http.Post(srv.URL+tc.target, "application/json", bytes.NewBufferString(tc.body))
			} else if tc.method == http.MethodPut {
				req, _ := http.NewRequest(http.MethodPut, srv.URL+tc.target, nil)
				resp, err = http.DefaultClient.Do(req)
			} else {
				resp, err = http.Get(srv.URL + tc.target)
			}
			if err != nil {
				t.Fatal(err)
			}
			b := decodeExplore(t, resp)
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status=%d want %d (body=%+v)", resp.StatusCode, tc.wantStatus, b.Error)
			}
			if b.Error == nil || b.Error.Code != tc.wantCode {
				t.Fatalf("error code=%v want %s", b.Error, tc.wantCode)
			}
			if b.Error.Reason == "" {
				t.Fatal("error body must carry a renderable reason")
			}
			if b.RequestID == "" {
				t.Fatal("error response must carry requestId for correlation")
			}
		})
	}

	// The upstream fault reason must explain the exception and its source.
	resp, err := http.Get(srv.URL + "/api/explore?fault=upstream")
	if err != nil {
		t.Fatal(err)
	}
	b := decodeExplore(t, resp)
	if !b.Error.Retryable || b.Error.Source != "mock-upstream:facet-feed" {
		t.Fatalf("upstream error should be retryable with source: %+v", b.Error)
	}
}

func TestSnapshotEndpoint(t *testing.T) {
	p, srv := newTestServer(t)
	resp, err := http.Get(srv.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		OK       bool           `json:"ok"`
		Snapshot facet.Snapshot `json:"snapshot"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.OK || body.Snapshot.ID != p.Snapshot().ID || len(body.Snapshot.Records) != 26 {
		t.Fatalf("snapshot endpoint payload wrong: %+v", body)
	}
}
