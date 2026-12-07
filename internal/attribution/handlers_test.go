package attribution

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestServer() *httptest.Server {
	return httptest.NewServer(NewHandler(NewStore()).Routes())
}

func TestPostAndGetRoundTrip(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()

	body := `{"schemaVersion":"v1","sessionId":"s1","type":"report"}`
	res, err := http.Post(srv.URL+"/api/v1/attribution", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("post status = %d", res.StatusCode)
	}
	var receipt Receipt
	if err := json.NewDecoder(res.Body).Decode(&receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.ReceiptID == "" || receipt.SessionID != "s1" {
		t.Fatalf("bad receipt: %+v", receipt)
	}

	res2, err := http.Get(srv.URL + "/api/v1/attribution?sessionId=s1")
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	var report Report
	if err := json.NewDecoder(res2.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	if report.SessionID != "s1" || report.SchemaVersion != "v1" {
		t.Fatalf("bad report: %+v", report)
	}
}

func TestVersionMismatchRejected(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()

	stale := `{"schemaVersion":"v0","sessionId":"s1"}`
	res, err := http.Post(srv.URL+"/api/v1/attribution", "application/json", strings.NewReader(stale))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("stale payload status = %d, want 409", res.StatusCode)
	}

	res2, err := http.Get(srv.URL + "/api/v1/attribution?sessionId=s1")
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	if res2.StatusCode != http.StatusNotFound {
		t.Fatalf("stale data must not be readable from v1: %d", res2.StatusCode)
	}
}

func TestListOnlyReturnsRequestedVersion(t *testing.T) {
	srv := newTestServer()
	defer srv.Close()

	for _, version := range []string{"v1", "v2"} {
		payload := `{"schemaVersion":"` + version + `","sessionId":"s-` + version + `"}`
		res, err := http.Post(srv.URL+"/api/"+version+"/attribution", "application/json", strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}

	res, err := http.Get(srv.URL + "/api/v1/attribution")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		SchemaVersion string   `json:"schemaVersion"`
		Sessions      []Report `json:"sessions"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out.Sessions) != 1 || out.Sessions[0].SchemaVersion != "v1" {
		t.Fatalf("v1 list mixed in other versions: %+v", out.Sessions)
	}
}
