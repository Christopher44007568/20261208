package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"

	"fpdebug/internal/diff"
)

func (h *Harness) runStress() StressSummary {
	const total = 24
	scenarios := Scenarios()
	var wg sync.WaitGroup
	start := make(chan struct{})
	var mu sync.Mutex
	unique := map[string]bool{}
	replayExact := 0
	failed := 0

	for i := 0; i < total; i++ {
		scenario := scenarios[i%len(scenarios)]
		wg.Add(1)
		go func(i int, scenario Scenario) {
			defer wg.Done()
			<-start
			req := BuildRequest(i+100, scenario)
			req.RequestID = fmt.Sprintf("stress-%02d-%s", i, scenario.ReqID)
			payload, _ := json.Marshal(req)
			resp, err := http.Post(h.server.URL+"/api/focus/analyze", "application/json", bytes.NewReader(payload))
			if err != nil || resp.StatusCode != 200 {
				mu.Lock()
				failed++
				mu.Unlock()
				if resp != nil {
					resp.Body.Close()
				}
				return
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			recordID := resp.Header.Get("X-Fpdebug-Record-Id")
			replayBody, status := h.replay(recordID)
			mu.Lock()
			defer mu.Unlock()
			unique[recordID] = true
			if status == 200 && bytes.Equal(replayBody, body) {
				replayExact++
			} else {
				failed++
			}
		}(i, scenario)
	}
	close(start)
	wg.Wait()

	return StressSummary{Requests: total, UniqueRecords: len(unique),
		ReplayExact: replayExact, Failed: failed}
}

func (h *Harness) runDiffs(calls []Call) []DiffSection {
	specs := []struct {
		name       string
		reqA       string
		reqB       string
		wantKind   string
		wantChange string
	}{
		{"baseline -> advanced-open", "sim-baseline", "sim-advanced-open",
			"reason-cleared", "chg-reveal-advanced"},
		{"baseline -> modal-open", "sim-baseline", "sim-modal-open",
			"overlay-opened", "chg-modal-open"},
		{"add-row -> remove-row", "sim-add-row", "sim-remove-row",
			"node-removed", "chg-remove-row"},
	}
	byReq := map[string]Call{}
	for _, call := range calls {
		byReq[call.RequestID] = call
	}
	sections := make([]DiffSection, 0, len(specs))
	for _, spec := range specs {
		recordA := byReq[spec.reqA].RecordID
		recordB := byReq[spec.reqB].RecordID
		payload, _ := json.Marshal(map[string]string{
			"name": spec.name, "recordA": recordA, "recordB": recordB,
		})
		resp, err := http.Post(h.server.URL+"/api/focus/diff", "application/json", bytes.NewReader(payload))
		if err != nil || resp.StatusCode != 200 {
			status := 0
			if resp != nil {
				status = resp.StatusCode
				resp.Body.Close()
			}
			sections = append(sections, DiffSection{Name: spec.name,
				Checks: []Check{{Name: spec.name + "/http", OK: false,
					Detail: fmt.Sprintf("err=%v status=%d", err, status)}}})
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var report diff.Report
		_ = json.Unmarshal(body, &report)

		kindFound := false
		sourceFound := false
		for _, entry := range report.Entries {
			if entry.Kind == spec.wantKind {
				kindFound = true
			}
			if entry.Source.ChangeID == spec.wantChange {
				sourceFound = true
			}
		}
		ratio := 0.0
		if report.Summary.Total > 0 {
			ratio = float64(report.Summary.Traceable) / float64(report.Summary.Total)
		}
		checks := []Check{
			{Name: spec.name + "/has-" + spec.wantKind, OK: kindFound,
				Detail: fmt.Sprintf("entries=%d kinds=%v", report.Summary.Total, report.Summary.ByKind)},
			{Name: spec.name + "/source-" + spec.wantChange, OK: sourceFound,
				Detail: fmt.Sprintf("traceable %d/%d", report.Summary.Traceable, report.Summary.Total)},
			{Name: spec.name + "/all-sources-traceable", OK: ratio == 1.0,
				Detail: fmt.Sprintf("traceableRatio=%.2f", ratio)},
		}
		sections = append(sections, DiffSection{
			Name: spec.name, RecordA: recordA, RecordB: recordB,
			TotalEntries: report.Summary.Total, Blockers: report.Summary.Blockers,
			WantKind: spec.wantKind, WantChangeID: spec.wantChange,
			ExpectedKindFound: kindFound, ExpectedSourceFound: sourceFound,
			TraceableRatio: ratio, Report: report, Checks: checks,
		})
	}
	return sections
}
