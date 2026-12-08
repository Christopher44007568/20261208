package dqrulebench

// BoundaryCase is one generated boundary-data record with its expectation and
// the engine's actual outcome plus an explicit status.
type BoundaryCase struct {
	ID          string     `json:"id"`
	Group       string     `json:"group"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	RuleID      string     `json:"ruleId"`
	Object      DataObject `json:"object"`
	ExpectHit   bool       `json:"expectHit"`
	ActualHit   bool       `json:"actualHit"`
	ExpectError bool       `json:"expectError,omitempty"`
	ActualError string     `json:"actualError,omitempty"`
	Status      string     `json:"status"`
	OK          bool       `json:"ok"`
	Detail      string     `json:"detail"`
}

// ScenarioReport is one end-to-end invariant scenario exercised by the
// self-check runner.
type ScenarioReport struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Status      string   `json:"status"`
	OK          bool     `json:"ok"`
	Steps       []string `json:"steps"`
	Detail      string   `json:"detail"`
}

// Report is the structured boundary-data artifact produced by the Go service
// and the dqbench command.
type Report struct {
	Service     string           `json:"service"`
	Version     string           `json:"version"`
	GeneratedAt string           `json:"generatedAt"`
	Status      string           `json:"status"`
	Total       int              `json:"total"`
	Passed      int              `json:"passed"`
	Failed      int              `json:"failed"`
	Cases       []BoundaryCase   `json:"cases"`
	Scenarios   []ScenarioReport `json:"scenarios"`
}

func passScenario(name, desc string, steps []string, detail string, ok bool) ScenarioReport {
	status := "pass"
	if !ok {
		status = "fail"
	}
	return ScenarioReport{
		Name: name, Description: desc, Status: status, OK: ok,
		Steps: steps, Detail: detail,
	}
}

// AsAPIError extracts *APIError from an error.
func AsAPIError(err error) (*APIError, bool) {
	if err == nil {
		return nil, false
	}
	if ae, ok := err.(*APIError); ok {
		return ae, true
	}
	return nil, false
}
