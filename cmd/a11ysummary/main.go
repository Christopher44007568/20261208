// Command a11ysummary runs the accessible-summary boundary scenarios against
// the Go data simulator and prints a structured JSON report.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"a11ysummary"
)

func main() {
	out := flag.String("o", "", "write report to file instead of stdout")
	flag.Parse()

	report := buildReport()

	enc, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "marshal report:", err)
		os.Exit(1)
	}
	if *out != "" {
		if err := os.WriteFile(*out, append(enc, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "write report:", err)
			os.Exit(1)
		}
		return
	}
	os.Stdout.Write(append(enc, '\n'))
}

// Report mirrors the boundary artifact structure.
type Report struct {
	GeneratedAt    time.Time                       `json:"generatedAt"`
	Module         string                          `json:"module"`
	Versions       []a11ysummary.VersionDescriptor `json:"versions"`
	MergeScenario  MergeScenarioReport             `json:"mergeScenario"`
	Cancellation   CancellationReport              `json:"cancellation"`
	DependencyWait DependencyWaitReport            `json:"dependencyWait"`
	Invariants     []Invariant                     `json:"invariants"`
	AllPassed      bool                            `json:"allPassed"`
}

type MergeScenarioReport struct {
	State                a11ysummary.SelectionState `json:"state"`
	V1                   *a11ysummary.Summary       `json:"v1"`
	V2                   *a11ysummary.Summary       `json:"v2"`
	V2WaitingCurrentEast *a11ysummary.Summary       `json:"v2WaitingCurrentEast"`
	V3                   *a11ysummary.Summary       `json:"v3"`
}

type CancellationReport struct {
	CanceledRequestError  string `json:"canceledRequestError"`
	Independent           bool   `json:"independent"`
	SurvivingRequestError string `json:"survivingRequestError"`
	SurvivingRequestItems int    `json:"survivingRequestItems"`
}

type DependencyWaitReport struct {
	BlockedBeforeRefill        bool                    `json:"blockedBeforeRefill"`
	IntermediateWaitingSummary *a11ysummary.Summary    `json:"intermediateWaitingSummary"`
	FinalResolution            *a11ysummary.Resolution `json:"finalResolution"`
	Passed                     bool                    `json:"passed"`
}

type Invariant struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

func mergeState() a11ysummary.SelectionState {
	return a11ysummary.SelectionState{
		Version:        "v1",
		CurrentGroupID: "g-north",
		SelectedIDs:    []string{"item-00001", "item-00002", "item-00401", "item-00801"},
		ExcludedIDs:    []string{"item-00002", "item-00402"},
		FocusItemID:    "item-00001",
	}
}

func mustFetch(sim *a11ysummary.Simulator, version string) *a11ysummary.Payload {
	p, err := sim.Fetch(context.Background(), version, a11ysummary.FetchOptions{})
	if err != nil {
		panic(err)
	}
	return p
}

func buildReport() *Report {
	sim := a11ysummary.NewSimulator()
	report := &Report{
		GeneratedAt: time.Now(),
		Module:      "a11ysummary",
		Versions:    sim.Versions(),
	}

	// Merge scenario: same selection state across versions.
	state := mergeState()
	v1 := a11ysummary.MergeSummary(mustFetch(sim, "v1"), state)
	v2 := a11ysummary.MergeSummary(mustFetch(sim, "v2"), state)
	eastState := state
	eastState.CurrentGroupID = "g-east"
	v2East := a11ysummary.MergeSummary(mustFetch(sim, "v2"), eastState)
	v3 := a11ysummary.MergeSummary(mustFetch(sim, "v3"), state)
	report.MergeScenario = MergeScenarioReport{State: state, V1: v1, V2: v2, V2WaitingCurrentEast: v2East, V3: v3}

	report.Cancellation = runCancellationScenario(sim)
	report.DependencyWait = runDependencyWaitScenario(sim)

	report.Invariants = []Invariant{
		checkMergeCounts(v1),
		checkMissingDepsNoDefault(v2East),
		checkIndependentCancel(report.Cancellation),
		checkWaitForRefill(report.DependencyWait),
	}
	report.AllPassed = true
	for _, inv := range report.Invariants {
		if !inv.Passed {
			report.AllPassed = false
		}
	}
	return report
}

func runCancellationScenario(sim *a11ysummary.Simulator) CancellationReport {
	ctxA, cancelA := context.WithCancel(context.Background())
	type result struct {
		err   error
		items int
	}
	chA, chB := make(chan result, 1), make(chan result, 1)
	go func() {
		_, err := sim.Fetch(ctxA, "v1", a11ysummary.FetchOptions{})
		chA <- result{err: err}
	}()
	go func() {
		p, err := sim.Fetch(context.Background(), "v3", a11ysummary.FetchOptions{Limit: 600})
		r := result{err: err}
		if p != nil {
			r.items = len(p.Items)
		}
		chB <- r
	}()
	time.Sleep(5 * time.Millisecond)
	cancelA()
	ra, rb := <-chA, <-chB

	rep := CancellationReport{SurvivingRequestItems: rb.items}
	if ra.err != nil {
		rep.CanceledRequestError = ra.err.Error()
	}
	if rb.err != nil {
		rep.SurvivingRequestError = rb.err.Error()
	}
	rep.Independent = ra.err != nil && rb.err == nil
	return rep
}

func runDependencyWaitScenario(sim *a11ysummary.Simulator) DependencyWaitReport {
	sim.DeleteGroupProfile("live", "g-east")

	state := a11ysummary.SelectionState{CurrentGroupID: "g-east", FocusItemID: "item-00401"}
	rep := DependencyWaitReport{}

	blocked, err := sim.Fetch(context.Background(), "live", a11ysummary.FetchOptions{})
	if err != nil {
		panic(err)
	}
	rep.IntermediateWaitingSummary = a11ysummary.MergeSummary(blocked, state)

	resolver := a11ysummary.NewResolver(sim)
	type outcome struct {
		res *a11ysummary.Resolution
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := resolver.Resolve(context.Background(), "live", state)
		done <- outcome{res, err}
	}()

	select {
	case <-done:
		rep.BlockedBeforeRefill = false
	case <-time.After(3*20*time.Millisecond + 40*time.Millisecond):
		rep.BlockedBeforeRefill = true
	}

	sim.RefillGroupProfile("live", "g-east")
	o := <-done
	if o.err != nil {
		panic(o.err)
	}
	rep.FinalResolution = o.res
	rep.Passed = rep.BlockedBeforeRefill && o.res.Waited &&
		o.res.Summary.Status == a11ysummary.StatusReady &&
		o.res.Summary.CurrentGroup.Label == "华东分组"
	return rep
}

func checkMergeCounts(s *a11ysummary.Summary) Invariant {
	ok := s.SelectedTotal == 3 && s.ExcludedTotal == 2 &&
		s.CurrentGroup.Selected == 1 && len(s.CrossFilterGroups) == 6
	return Invariant{
		Name:   "merge-counts",
		Passed: ok,
		Detail: fmt.Sprintf("有效已选 %d（排除优先）、排除 %d、当前华北组已选 %d，跨 %d 组合并",
			s.SelectedTotal, s.ExcludedTotal, s.CurrentGroup.Selected, len(s.CrossFilterGroups)),
	}
}

func checkMissingDepsNoDefault(s *a11ysummary.Summary) Invariant {
	ok := s.Status == a11ysummary.StatusWaitingDependencies &&
		s.CurrentGroup.Label == "" && s.CurrentGroup.PendingDependencies
	return Invariant{
		Name:   "missing-deps-no-default",
		Passed: ok,
		Detail: "v2 等待状态且华东标签为空、播报只引用稳定 id",
	}
}

func checkIndependentCancel(c CancellationReport) Invariant {
	ok := c.Independent && c.SurvivingRequestItems == 600 && c.SurvivingRequestError == ""
	return Invariant{
		Name:   "independent-cancel",
		Passed: ok,
		Detail: fmt.Sprintf("canceledA=%t survivingBItems=%d", c.Independent, c.SurvivingRequestItems),
	}
}

func checkWaitForRefill(d DependencyWaitReport) Invariant {
	events := 0
	if d.FinalResolution != nil {
		events = len(d.FinalResolution.Events)
	}
	ok := d.Passed && events == 6
	current := ""
	if d.FinalResolution != nil {
		current = d.FinalResolution.Summary.CurrentGroup.Label
	}
	return Invariant{
		Name:   "wait-for-refill",
		Passed: ok,
		Detail: fmt.Sprintf("earlyReturn=%t waited=%t status=%s current=%q events=%d",
			!d.BlockedBeforeRefill, d.FinalResolution.Waited,
			d.FinalResolution.Summary.Status, current, events),
	}
}
