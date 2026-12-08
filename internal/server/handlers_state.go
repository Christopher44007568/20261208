package server

import (
	"net/http"

	"cspreplay/internal/group"
	"cspreplay/internal/store"
)

// LatestSummary is the newest verdict known for one event.
type LatestSummary struct {
	EventID            string `json:"eventId"`
	Decision           string `json:"decision"`
	Allowed            bool   `json:"allowed"`
	PolicyID           string `json:"policyId"`
	PolicyRevision     int    `json:"policyRevision"`
	RunID              string `json:"runId"`
	RunSeq             int    `json:"runSeq"`
	GoverningDirective string `json:"governingDirective"`
	MatchedSource      string `json:"matchedSource,omitempty"`
	Reason             string `json:"reason"`
	CheckedAt          string `json:"checkedAt"`
}

type stateResponse struct {
	Data         store.Data                `json:"data"`
	Groups       map[string][]*group.Group `json:"groups"`
	Latest       map[string]LatestSummary  `json:"latest"`
	TestEndpoint map[string]any            `json:"testEndpoint"`
}

func (srv *Server) handleState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, srv.stateDTO())
}

func (srv *Server) stateDTO() stateResponse {
	d := srv.Store.Snapshot()
	resp := stateResponse{
		Data:   d,
		Groups: map[string][]*group.Group{},
		Latest: latestVerdicts(d.Runs),
		TestEndpoint: map[string]any{
			"version":       TestEndpointVersion,
			"versions":      TestEndpointVersions,
			"versionHeader": "X-CSP-Test-Version",
			"compareUrl":    "/api/test/version/compare?a=test-endpoint-v1&b=" + TestEndpointVersion,
		},
	}
	for _, dim := range []string{group.DimensionPage, group.DimensionResource, group.DimensionDirective} {
		resp.Groups[dim] = group.Build(dim, d.Events)
	}
	return resp
}

func latestVerdicts(runs []*store.Run) map[string]LatestSummary {
	latest := map[string]LatestSummary{}
	for _, run := range runs {
		if run.Status != "completed" && run.Status != "canceled" && run.Status != "failed" {
			continue
		}
		for _, v := range run.Results {
			latest[v.EventID] = LatestSummary{
				EventID:            v.EventID,
				Decision:           v.Decision,
				Allowed:            v.Allowed,
				PolicyID:           v.PolicyID,
				PolicyRevision:     v.PolicyRevision,
				RunID:              run.ID,
				RunSeq:             run.Seq,
				GoverningDirective: v.GoverningDirective,
				MatchedSource:      v.MatchedSource,
				Reason:             v.Reason,
				CheckedAt:          v.CheckedAt,
			}
		}
	}
	return latest
}

func (srv *Server) handleGroups(w http.ResponseWriter, r *http.Request) {
	dim := r.URL.Query().Get("dimension")
	if dim == "" {
		dim = group.DimensionDirective
	}
	if !group.ValidDimension(dim) {
		writeError(w, http.StatusBadRequest, "dimension 必须是 page | resource | directive")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dimension": dim,
		"groups":    group.Build(dim, srv.Store.Events()),
	})
}

func (srv *Server) handleEventDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ev, ok := srv.Store.Event(id)
	if !ok {
		writeError(w, http.StatusNotFound, "事件不存在: "+id)
		return
	}
	timeline := srv.Store.EventTimeline(id)
	var capturedPolicy string
	if ev.CapturedPolicyHash != "" {
		if t, ok := srv.Store.CapturedPolicy(ev.CapturedPolicyHash); ok {
			capturedPolicy = t
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"event":          ev,
		"timeline":       timeline,
		"capturedPolicy": capturedPolicy,
	})
}

func (srv *Server) handleSampleFixture(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="sample-csp-reports.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(srv.SeedReports)
}

func (srv *Server) handleCapturedPolicy(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	text, ok := srv.Store.CapturedPolicy(hash)
	if !ok {
		writeError(w, http.StatusNotFound, "未找到该原始策略快照: "+hash)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hash": hash, "policy": text})
}
