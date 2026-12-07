package reltime

import "fmt"

const (
	Contract      = "reltime.sim/v1"
	SchemaVersion = 1
	EngineVersion = "2026.12.08-r1"
	DefaultTZ     = "Asia/Shanghai"
)

type Boundary struct {
	EntrySeconds    int  `json:"entrySeconds"`
	NextSeconds     int  `json:"nextSeconds"`
	AtEntryBoundary bool `json:"atEntryBoundary"`
	AtNextBoundary  bool `json:"atNextBoundary"`
}

type Fallback struct {
	Used              bool   `json:"used"`
	Reason            string `json:"reason"`
	RequestedCategory string `json:"requestedCategory,omitempty"`
	ResolvedCategory  string `json:"resolvedCategory,omitempty"`
	MissingCategory   string `json:"missingCategory,omitempty"`
	FallbackLocale    string `json:"fallbackLocale,omitempty"`
	Detail            string `json:"detail"`
}

type EngineError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type Result struct {
	Status         string       `json:"status"`
	CaseID         string       `json:"caseId"`
	ScenarioKind   string       `json:"scenarioKind,omitempty"`
	Locale         string       `json:"locale"`
	ReferenceTime  string       `json:"referenceTime"`
	TargetTime     string       `json:"targetTime"`
	Timezone       string       `json:"timezone"`
	DeltaSeconds   int64        `json:"deltaSeconds"`
	Direction      string       `json:"direction"`
	Bucket         string       `json:"bucket"`
	Unit           string       `json:"unit"`
	Count          int64        `json:"count"`
	PluralRuleID   string       `json:"pluralRuleId,omitempty"`
	PluralCategory string       `json:"pluralCategory,omitempty"`
	Text           *string      `json:"text"`
	DateText       string       `json:"dateText,omitempty"`
	Boundary       Boundary     `json:"boundary"`
	Fallback       *Fallback    `json:"fallback,omitempty"`
	Error          *EngineError `json:"error,omitempty"`
	Source         string       `json:"source,omitempty"`
}

type EvaluateRequest struct {
	ReferenceTime string   `json:"referenceTime"`
	TargetTime    string   `json:"targetTime"`
	Timezone      string   `json:"timezone"`
	Locales       []string `json:"locales"`
}

type EvaluateResponse struct {
	Version       string   `json:"version"`
	EngineVersion string   `json:"engineVersion"`
	Contract      string   `json:"contract"`
	ReferenceTime string   `json:"referenceTime"`
	TargetTime    string   `json:"targetTime"`
	Timezone      string   `json:"timezone"`
	Results       []Result `json:"results"`
	FallbackCount int      `json:"fallbackCount"`
	MissingCount  int      `json:"missingCount"`
}

func textPtr(s string) *string { return &s }

func directionFor(delta int64) string {
	switch {
	case delta < 0:
		return "past"
	case delta > 0:
		return "future"
	default:
		return "now"
	}
}

func bucketFor(delta int64) (bucket, unit string, count int64, entry, next int) {
	abs := delta
	if abs < 0 {
		abs = -abs
	}
	switch {
	case abs < 60:
		return "just", "second", 0, 0, 60
	case abs < 3600:
		return "minute", "minute", abs / 60, 60, 3600
	case abs < 86400:
		return "hour", "hour", abs / 3600, 3600, 86400
	default:
		return "day", "day", abs / 86400, 86400, 0
	}
}

func clipSeconds(delta int64) int64 {
	if delta < 0 {
		return -delta
	}
	return delta
}

func fmtDelta(delta int64) string {
	return fmt.Sprintf("%+d", delta)
}
