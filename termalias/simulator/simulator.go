// Package simulator emulates the upstream terminology alias interface used
// by the local alias-conflict tool. It serves an explicit empty-result
// sample so callers can exercise (and retry) the "no remote conflicts"
// path without mistaking placeholder data for a final answer.
package simulator

import (
	"errors"
	"time"

	"termalias/term"
)

// Response is the wire shape returned by the emulated interface.
type Response struct {
	// Placeholder is true for canned/demo payloads. Consumers must never
	// treat a placeholder response as the final authoritative answer.
	Placeholder bool           `json:"placeholder"`
	Empty       bool           `json:"empty"`
	GeneratedAt time.Time      `json:"generatedAt"`
	Source      string         `json:"source"`
	Aliases     []term.Alias   `json:"aliases,omitempty"`
	Concepts    []term.Concept `json:"concepts,omitempty"`
	Message     string         `json:"message,omitempty"`
}

// Provider abstracts the remote conflict interface.
type Provider interface {
	FetchConflicts() (Response, error)
}

// ErrTransient signals a retriable upstream failure.
var ErrTransient = errors.New("simulator: transient upstream failure")

// Mode controls canned behavior of the emulated endpoint.
type Mode int

const (
	ModeEmpty Mode = iota
	ModeTransient
	ModeSample
)

// Simulator is an in-process Provider.
type Simulator struct {
	mode          Mode
	failuresLeft  int
	sampleAliases []term.Alias
	sampleConcept []term.Concept
	calls         int
}

// New builds a simulator. With ModeTransient, failuresLeft transient errors
// are returned before the empty sample is served, enabling local retry.
func New(mode Mode, failuresLeft int, aliases []term.Alias, concepts []term.Concept) *Simulator {
	return &Simulator{
		mode:          mode,
		failuresLeft:  failuresLeft,
		sampleAliases: aliases,
		sampleConcept: concepts,
	}
}

func (s *Simulator) Calls() int { return s.calls }

// FetchConflicts implements Provider.
func (s *Simulator) FetchConflicts() (Response, error) {
	s.calls++
	switch s.mode {
	case ModeTransient:
		if s.failuresLeft > 0 {
			s.failuresLeft--
			return Response{}, ErrTransient
		}
		return s.emptyPayload(), nil
	case ModeSample:
		return Response{
			Placeholder: true,
			Empty:       false,
			GeneratedAt: time.Now().UTC(),
			Source:      "local-simulator:sample",
			Aliases:     append([]term.Alias(nil), s.sampleAliases...),
			Concepts:    append([]term.Concept(nil), s.sampleConcept...),
			Message:     "canned sample data; not an authoritative result",
		}, nil
	default:
		return s.emptyPayload(), nil
	}
}

func (s *Simulator) emptyPayload() Response {
	return Response{
		Placeholder: true,
		Empty:       true,
		GeneratedAt: time.Now().UTC(),
		Source:      "local-simulator:empty-result-sample",
		Message:     "empty result sample: no remote alias conflicts reported",
	}
}

// IsPlaceholder reports whether a response is canned/non-authoritative.
func IsPlaceholder(r Response) bool { return r.Placeholder }
