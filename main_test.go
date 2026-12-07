package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOperationsScenarios(t *testing.T) {
	mux := buildMux()

	tests := []struct {
		name         string
		query        string
		wantStatus   int
		wantCount    int
		wantScenario string
	}{
		{"default", "scenario=default", http.StatusOK, 6, "default"},
		{"empty result", "scenario=empty", http.StatusOK, 0, "empty"},
		{"stress includes errors", "scenario=stress", http.StatusOK, 8, "stress"},
		{"empty with role filter", "scenario=empty&role=focus", http.StatusOK, 0, "empty"},
		{"role filter", "scenario=default&role=focus", http.StatusOK, 1, "default"},
		{"kind filter", "scenario=default&kind=color-mix", http.StatusOK, 3, "default"},
		{"combined filters", "scenario=default&role=text&kind=static", http.StatusOK, 1, "default"},
		{"unknown scenario", "scenario=nope", http.StatusBadRequest, 0, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/color-operations?"+tt.query, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Content-Type"); tt.wantStatus == http.StatusOK &&
				got != "application/json; charset=utf-8" {
				t.Fatalf("content-type = %q", got)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}

			var resp operationsResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if resp.Scenario != tt.wantScenario {
				t.Errorf("scenario = %q, want %q", resp.Scenario, tt.wantScenario)
			}
			if resp.Count != tt.wantCount || len(resp.Results) != tt.wantCount {
				t.Errorf("count = %d/%d, want %d", resp.Count, len(resp.Results), tt.wantCount)
			}
		})
	}
}

func TestScenarioList(t *testing.T) {
	mux := buildMux()
	req := httptest.NewRequest(http.MethodGet, "/api/scenarios", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var resp struct {
		Scenarios []scenarioDef `json:"scenarios"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Scenarios) != 3 {
		t.Fatalf("scenarios = %d, want 3", len(resp.Scenarios))
	}
	if !resp.Scenarios[1].Empty {
		t.Error("empty scenario must be flagged")
	}
}

func buildMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/scenarios", handleScenarios)
	mux.HandleFunc("GET /api/color-operations", handleOperations)
	return mux
}
