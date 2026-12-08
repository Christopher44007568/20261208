package main

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
)

const (
	defaultVersion = "scroll-direction-debug.v1"
	matchTolerance = 1.0
)

type scrollMetrics struct {
	ScrollLeft  float64 `json:"scrollLeft"`
	ScrollWidth float64 `json:"scrollWidth"`
	ClientWidth float64 `json:"clientWidth"`
}

type scrollIntent struct {
	Direction string  `json:"direction"`
	Distance  float64 `json:"distance"`
}

type simulateRequest struct {
	Version          string        `json:"version"`
	ContentDirection string        `json:"contentDirection"`
	ContainerMode    string        `json:"containerMode"`
	ScrollModel      string        `json:"scrollModel"`
	Scope            string        `json:"scope"`
	Action           string        `json:"action"`
	Intent           scrollIntent  `json:"intent"`
	Before           scrollMetrics `json:"before"`
	After            scrollMetrics `json:"after"`
}

type scrollPoint struct {
	ScrollLeft float64 `json:"scrollLeft"`
	Progress   float64 `json:"progress"`
	MaxScroll  float64 `json:"maxScroll"`
}

type simulatedPoint struct {
	scrollPoint
	NativeDelta  float64 `json:"nativeDelta"`
	LogicalDelta float64 `json:"logicalDelta"`
}

type simulationComparison struct {
	Matches         bool    `json:"matches"`
	Tolerance       float64 `json:"tolerance"`
	LogicalDrift    float64 `json:"logicalDrift"`
	NativeDrift     float64 `json:"nativeDrift"`
	ExpectedLogical float64 `json:"expectedLogical"`
	ActualLogical   float64 `json:"actualLogical"`
}

type simulateResponse struct {
	Version         string               `json:"version"`
	Schema          string               `json:"schema"`
	AcceptedVersion bool                 `json:"acceptedVersion"`
	Direction       directionSummary     `json:"direction"`
	ScrollModel     string               `json:"scrollModel"`
	Scope           string               `json:"scope"`
	Action          string               `json:"action"`
	Before          scrollPoint          `json:"before"`
	Actual          simulatedPoint       `json:"actual"`
	Simulated       simulatedPoint       `json:"simulated"`
	Comparison      simulationComparison `json:"comparison"`
}

type directionSummary struct {
	Content       string `json:"content"`
	Container     string `json:"container"`
	EffectiveAxis string `json:"effectiveAxis"`
	ContentOrder  string `json:"contentOrder"`
}

func normalizeScrollLeft(native float64, mode string, max float64) float64 {
	switch mode {
	case "negative":
		return -native
	case "reverse":
		return max - native
	default:
		return native
	}
}

func nativeScrollLeft(logical float64, mode string, max float64) float64 {
	switch mode {
	case "negative":
		return -logical
	case "reverse":
		return max - logical
	default:
		return logical
	}
}

func clamp(value, min, max float64) float64 {
	return math.Max(min, math.Min(max, value))
}

func modelFor(containerMode, requested string) string {
	if containerMode != "rtl" {
		return "normal"
	}
	switch requested {
	case "negative", "reverse":
		return requested
	default:
		return "negative"
	}
}

func (s *simulateRequest) validate() string {
	if strings.TrimSpace(s.Version) == "" {
		return "version is required and must match the client request version"
	}
	if s.ContentDirection != "ltr" && s.ContentDirection != "rtl" {
		return "contentDirection must be ltr or rtl"
	}
	if s.ContainerMode != "ltr" && s.ContainerMode != "rtl" {
		return "containerMode must be ltr or rtl"
	}
	if s.Scope != "outer" && s.Scope != "inner" {
		return "scope must be outer or inner"
	}
	if s.Action != "swipe" && s.Action != "wheel" && s.Action != "keyboard" && s.Action != "programmatic" {
		return "action must be swipe, wheel, keyboard, or programmatic"
	}
	if s.Intent.Direction != "forward" && s.Intent.Direction != "backward" {
		return "intent.direction must be forward or backward"
	}
	if math.IsNaN(s.Intent.Distance) || math.IsInf(s.Intent.Distance, 0) || s.Intent.Distance < 0 {
		return "intent.distance must be a non-negative number"
	}
	return ""
}

func simulate(req simulateRequest) simulateResponse {
	model := modelFor(req.ContainerMode, req.ScrollModel)
	beforeMax := math.Max(0, req.Before.ScrollWidth-req.Before.ClientWidth)
	afterMax := math.Max(0, req.After.ScrollWidth-req.After.ClientWidth)
	beforeLogical := normalizeScrollLeft(req.Before.ScrollLeft, model, beforeMax)
	afterLogical := normalizeScrollLeft(req.After.ScrollLeft, model, afterMax)

	expectedLogical := beforeLogical + req.Intent.Distance
	if req.Intent.Direction == "backward" {
		expectedLogical = beforeLogical - req.Intent.Distance
	}
	expectedLogical = clamp(expectedLogical, 0, beforeMax)
	simulatedNative := nativeScrollLeft(expectedLogical, model, beforeMax)

	actual := simulatedPoint{
		scrollPoint: scrollPoint{
			ScrollLeft: req.After.ScrollLeft,
			Progress:   progress(afterLogical, afterMax),
			MaxScroll:  afterMax,
		},
		NativeDelta:  req.After.ScrollLeft - req.Before.ScrollLeft,
		LogicalDelta: afterLogical - beforeLogical,
	}
	simulated := simulatedPoint{
		scrollPoint: scrollPoint{
			ScrollLeft: simulatedNative,
			Progress:   progress(expectedLogical, beforeMax),
			MaxScroll:  beforeMax,
		},
		NativeDelta:  simulatedNative - req.Before.ScrollLeft,
		LogicalDelta: expectedLogical - beforeLogical,
	}
	logicalDrift := afterLogical - expectedLogical
	nativeDrift := actual.NativeDelta - simulated.NativeDelta
	matches := math.Abs(actual.ScrollLeft-simulated.ScrollLeft) <= matchTolerance &&
		math.Abs(actual.LogicalDelta-simulated.LogicalDelta) <= matchTolerance &&
		math.Abs(nativeDrift) <= matchTolerance

	axis := "positive"
	if model == "negative" || model == "reverse" {
		axis = "rtl-" + model
	}
	order := "source-order-locked"

	return simulateResponse{
		Version:         req.Version,
		Schema:          defaultVersion,
		AcceptedVersion: req.Version == defaultVersion,
		Direction: directionSummary{
			Content:       req.ContentDirection,
			Container:     req.ContainerMode,
			EffectiveAxis: axis,
			ContentOrder:  order,
		},
		ScrollModel: model,
		Scope:       req.Scope,
		Action:      req.Action,
		Before: scrollPoint{
			ScrollLeft: req.Before.ScrollLeft,
			Progress:   progress(beforeLogical, beforeMax),
			MaxScroll:  beforeMax,
		},
		Actual:    actual,
		Simulated: simulated,
		Comparison: simulationComparison{
			Matches:         matches,
			Tolerance:       matchTolerance,
			LogicalDrift:    logicalDrift,
			NativeDrift:     nativeDrift,
			ExpectedLogical: expectedLogical,
			ActualLogical:   afterLogical,
		},
	}
}

func progress(logical, max float64) float64 {
	if max <= 0 {
		return 0
	}
	return clamp(logical/max, 0, 1)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func simulateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	var req simulateRequest
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	if message := req.validate(); message != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": message})
		return
	}
	writeJSON(w, http.StatusOK, simulate(req))
}
