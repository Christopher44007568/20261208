package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"fpdebug/internal/diff"
	"fpdebug/internal/model"
	"fpdebug/internal/server"
	"fpdebug/internal/store"
)

// Check is one assertion result in the simulation report.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// Call summarizes one concurrent analyze request.
type Call struct {
	Scenario        string  `json:"scenario"`
	Label           string  `json:"label"`
	RequestID       string  `json:"requestId"`
	RecordID        string  `json:"recordId"`
	HTTPStatus      int     `json:"httpStatus"`
	TargetID        string  `json:"targetId"`
	TargetReachable bool    `json:"targetReachable"`
	AnchorID        string  `json:"anchorId"`
	ReplayEqual     bool    `json:"replayEqual"`
	IsolationOK     bool    `json:"isolationOk"`
	Checks          []Check `json:"checks"`
}

// DiffSection records one traceable comparison and its checks.
type DiffSection struct {
	Name                string      `json:"name"`
	RecordA             string      `json:"recordA"`
	RecordB             string      `json:"recordB"`
	TotalEntries        int         `json:"totalEntries"`
	Blockers            int         `json:"blockers"`
	WantKind            string      `json:"wantKind"`
	WantChangeID        string      `json:"wantChangeId"`
	ExpectedKindFound   bool        `json:"expectedKindFound"`
	ExpectedSourceFound bool        `json:"expectedSourceFound"`
	TraceableRatio      float64     `json:"traceableRatio"`
	Report              diff.Report `json:"report"`
	Checks              []Check     `json:"checks"`
}

// ConcurrencySummary reports isolation across parallel requests.
type ConcurrencySummary struct {
	ScenarioRequests    int  `json:"scenarioRequests"`
	Parallel            bool `json:"parallel"`
	UniqueRecords       int  `json:"uniqueRecords"`
	ReplayExact         int  `json:"replayExact"`
	IsolationViolations int  `json:"isolationViolations"`
}

// StressSummary reports the high-concurrency replay pass.
type StressSummary struct {
	Requests      int `json:"requests"`
	UniqueRecords int `json:"uniqueRecords"`
	ReplayExact   int `json:"replayExact"`
	Failed        int `json:"failed"`
}

// Report is the full simulation artifact.
type Report struct {
	SchemaVersion string             `json:"schemaVersion"`
	GeneratedAt   string             `json:"generatedAt"`
	BatchID       string             `json:"batchId"`
	Service       string             `json:"service"`
	Concurrency   ConcurrencySummary `json:"concurrency"`
	Calls         []Call             `json:"calls"`
	Stress        StressSummary      `json:"stress"`
	Diffs         []DiffSection      `json:"diffs"`
	Checks        []Check            `json:"checks"`
	Summary       FinalSummary       `json:"summary"`
}

// FinalSummary aggregates every check.
type FinalSummary struct {
	OK           bool `json:"ok"`
	PassedChecks int  `json:"passedChecks"`
	FailedChecks int  `json:"failedChecks"`
	TotalChecks  int  `json:"totalChecks"`
}

// Harness executes the full concurrency and replay verification.
type Harness struct {
	server *httptest.Server
	store  *store.Store
}

func NewHarness() *Harness {
	records := store.New()
	handler := server.New(records, "").Handler()
	return &Harness{server: httptest.NewServer(handler), store: records}
}

func (h *Harness) URL() string { return h.server.URL }

func (h *Harness) Close() { h.server.Close() }

type callResult struct {
	call   Call
	body   []byte
	checks []Check
}

// Run executes parallel scenario requests and replay/diff verification.
func (h *Harness) Run() Report {
	scenarios := Scenarios()
	results := make([]callResult, len(scenarios))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, scenario := range scenarios {
		wg.Add(1)
		go func(i int, scenario Scenario) {
			defer wg.Done()
			<-start
			results[i] = h.runOne(i, scenario)
		}(i, scenario)
	}
	close(start)
	wg.Wait()

	calls := make([]Call, len(results))
	for i, result := range results {
		calls[i] = result.call
	}

	unique := map[string]bool{}
	replayExact := 0
	violations := 0
	allChecks := []Check{}
	for _, result := range results {
		unique[result.call.RecordID] = true
		if result.call.ReplayEqual {
			replayExact++
		}
		if !result.call.IsolationOK {
			violations++
		}
		allChecks = append(allChecks, result.checks...)
	}

	stress := h.runStress()
	diffs := h.runDiffs(calls)
	for _, section := range diffs {
		allChecks = append(allChecks, section.Checks...)
	}

	passed, failed := 0, 0
	for _, check := range allChecks {
		if check.OK {
			passed++
		} else {
			failed++
		}
	}
	return Report{
		SchemaVersion: "fpdebug/sim-report/v1",
		GeneratedAt:   time.Now().Format(time.RFC3339),
		BatchID:       "focus-sim-" + fmt.Sprintf("%d", time.Now().UnixMilli()),
		Service:       "fpdebug Go HTTP response service (in-process httptest)",
		Concurrency: ConcurrencySummary{
			ScenarioRequests: len(scenarios), Parallel: true,
			UniqueRecords: len(unique), ReplayExact: replayExact,
			IsolationViolations: violations,
		},
		Calls:  calls,
		Stress: stress,
		Diffs:  diffs,
		Checks: allChecks,
		Summary: FinalSummary{OK: failed == 0, PassedChecks: passed,
			FailedChecks: failed, TotalChecks: len(allChecks)},
	}
}

func (h *Harness) runOne(index int, scenario Scenario) callResult {
	req := BuildRequest(index, scenario)
	payload, _ := json.Marshal(req)
	httpResp, err := http.Post(h.server.URL+"/api/focus/analyze", "application/json", bytes.NewReader(payload))
	checks := []Check{}
	if err != nil {
		return callResult{call: Call{Scenario: scenario.Name, Label: scenario.Label,
			RequestID: scenario.ReqID, HTTPStatus: 0, IsolationOK: false},
			checks: []Check{{Name: scenario.Name + "/http", OK: false, Detail: err.Error()}}}
	}
	defer httpResp.Body.Close()
	body, _ := io.ReadAll(httpResp.Body)
	recordID := httpResp.Header.Get("X-Fpdebug-Record-Id")

	var response model.AnalyzeResponse
	_ = json.Unmarshal(body, &response)

	checks = append(checks,
		Check{Name: scenario.Name + "/http-200", OK: httpResp.StatusCode == 200},
		Check{Name: scenario.Name + "/record-id", OK: recordID != "", Detail: recordID},
		Check{Name: scenario.Name + "/request-echo", OK: response.RequestID == scenario.ReqID,
			Detail: "requestId=" + response.RequestID},
		Check{Name: scenario.Name + "/response-isolation", OK: response.MutationLabel == scenario.Label,
			Detail: "label=" + response.MutationLabel},
	)

	replayBody, replayStatus := h.replay(recordID)
	replayEqual := replayStatus == 200 && bytes.Equal(replayBody, body)
	checks = append(checks, Check{
		Name: scenario.Name + "/replay-byte-exact", OK: replayEqual,
		Detail: fmt.Sprintf("replay status=%d bytes=%d/%d", replayStatus, len(replayBody), len(body)),
	})

	targetReachable := false
	gotBlocker := ""
	for _, node := range response.Nodes {
		if node.NodeID == scenario.Target {
			targetReachable = node.Reachable
			if len(node.Blockers) > 0 {
				gotBlocker = node.Blockers[0].Code
			}
		}
	}
	checks = append(checks, Check{
		Name: scenario.Name + "/target-reachability", OK: targetReachable == scenario.WantReachable,
		Detail: fmt.Sprintf("target=%s reachable=%v want=%v", scenario.Target, targetReachable, scenario.WantReachable),
	})
	if scenario.WantBlocker != "" {
		checks = append(checks, Check{
			Name: scenario.Name + "/concrete-reason", OK: gotBlocker == scenario.WantBlocker,
			Detail: fmt.Sprintf("want blocker %s; got [%s]", scenario.WantBlocker, gotBlocker),
		})
	}

	isolationOK := response.RequestID == scenario.ReqID && response.MutationLabel == scenario.Label &&
		response.Title == req.Title
	call := Call{
		Scenario: scenario.Name, Label: scenario.Label, RequestID: scenario.ReqID,
		RecordID: recordID, HTTPStatus: httpResp.StatusCode, TargetID: scenario.Target,
		TargetReachable: targetReachable, AnchorID: scenario.Anchor,
		ReplayEqual: replayEqual, IsolationOK: isolationOK, Checks: checks,
	}
	return callResult{call: call, body: body, checks: checks}
}

func (h *Harness) replay(recordID string) ([]byte, int) {
	resp, err := http.Get(h.server.URL + "/api/focus/replay?recordId=" + recordID)
	if err != nil {
		return nil, 0
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return body, resp.StatusCode
}
