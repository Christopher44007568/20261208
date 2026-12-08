package dqrulebench

import "time"

// BuildReport executes the boundary suite and all seven invariant scenarios
// against the real engine and returns the structured artifact report.
func BuildReport() *Report {
	cases := RunBoundaryCases()
	scenarios := []ScenarioReport{
		scenarioCycle(),
		scenarioIncremental(),
		scenarioEvidence(),
		scenarioExpectations(),
		scenarioDeleteObject(),
		scenarioCheckpoint(),
		scenarioSeparateStore(),
	}

	passed := 0
	for _, c := range cases {
		if c.OK {
			passed++
		}
	}
	for _, s := range scenarios {
		if s.OK {
			passed++
		}
	}
	total := len(cases) + len(scenarios)
	status := "ok"
	if passed != total {
		status = "failed"
	}
	return &Report{
		Service:     ServiceName,
		Version:     Version,
		GeneratedAt: time.Now().Format("2006-01-02 15:04:05.000"),
		Status:      status,
		Total:       total,
		Passed:      passed,
		Failed:      total - passed,
		Cases:       cases,
		Scenarios:   scenarios,
	}
}

// AllScenariosPass is a convenience for commands and tests.
func AllScenariosPass(r *Report) bool {
	if r == nil || r.Status != "ok" {
		return false
	}
	for _, c := range r.Cases {
		if !c.OK {
			return false
		}
	}
	for _, s := range r.Scenarios {
		if !s.OK {
			return false
		}
	}
	return true
}
