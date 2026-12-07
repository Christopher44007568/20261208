package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/typoadapter/internal/config"
	"example.com/typoadapter/internal/migrate"
	"example.com/typoadapter/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st := store.New()
	srv := httptest.NewServer(New(st, t.TempDir()))
	t.Cleanup(srv.Close)
	return srv, st
}

func TestHealthDownReturnsRetryable503(t *testing.T) {
	srv, _ := newTestServer(t)

	body := bytes.NewBufferString(`{"status":"down"}`)
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/health", body)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("health switch status = %d", res.StatusCode)
	}

	res, err = http.Get(srv.URL + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("config request while down status = %d", res.StatusCode)
	}
}

func TestResetOnlyTargetScript(t *testing.T) {
	srv, _ := newTestServer(t)

	put := map[string]any{"fontSizePx": 30, "lineHeight": 2, "readableWidthCh": 50}
	buf, _ := json.Marshal(put)
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/config/arabic", bytes.NewReader(buf))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("put arabic status = %d", res.StatusCode)
	}

	res, err = http.Post(srv.URL+"/api/config/arabic/reset", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	var reset struct {
		Script string                  `json:"script"`
		Config config.TypographyConfig `json:"config"`
	}
	if err := json.NewDecoder(res.Body).Decode(&reset); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if reset.Script != "arabic" || reset.Config != config.DefaultConfig()[config.Arabic] {
		t.Fatalf("reset returned unexpected payload: %+v", reset)
	}

	res, err = http.Get(srv.URL + "/api/config/latin")
	if err != nil {
		t.Fatal(err)
	}
	var latin config.TypographyConfig
	if err := json.NewDecoder(res.Body).Decode(&latin); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if latin != config.DefaultConfig()[config.Latin] {
		t.Fatal("latin config changed while resetting arabic")
	}
}

func TestRestoreEndpointReturnsDiffReport(t *testing.T) {
	srv, _ := newTestServer(t)
	payload := migrate.LegacyRequest{
		Version: "1.0",
		Values:  map[string]json.RawMessage{},
	}
	payload.Values["latin.font_size"] = json.RawMessage(`19`)
	payload.Values["legacy.kerning"] = json.RawMessage(`0.5`)
	buf, _ := json.Marshal(payload)

	res, err := http.Post(srv.URL+"/api/migrate/restore", "application/json", bytes.NewReader(buf))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("restore status = %d", res.StatusCode)
	}
	var report migrate.Report
	if err := json.NewDecoder(res.Body).Decode(&report); err != nil {
		t.Fatal(err)
	}
	if len(report.Diffs) != 1 || report.Diffs[0].Source != "latin.font_size" {
		t.Fatalf("diff list missing source link: %+v", report.Diffs)
	}
	if len(report.Unhandled) != 1 {
		t.Fatalf("unhandled items not preserved: %+v", report.Unhandled)
	}
}

func TestPutConfigRejectsUnknownFields(t *testing.T) {
	srv, _ := newTestServer(t)
	req, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/config/latin",
		bytes.NewReader([]byte(`{"fontSizePx":16,"lineHeight":1.5,"readableWidthCh":65,"extra":1}`)))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d", res.StatusCode)
	}
}
