package simulator

import (
	"errors"
	"testing"

	"termalias/term"
)

func TestEmptySampleIsPlaceholder(t *testing.T) {
	sim := New(ModeEmpty, 0, nil, nil)
	res, err := RetryFetch(sim, 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Empty || !IsPlaceholder(res.Response) {
		t.Fatalf("empty sample must be marked empty+placeholder: %+v", res)
	}
	if _, err := RequireAuthoritative(res); !errors.Is(err, ErrPlaceholderRejected) {
		t.Fatalf("placeholder must be rejected as authoritative, got %v", err)
	}
}

func TestTransientRetriesThenSucceedsLocally(t *testing.T) {
	sim := New(ModeTransient, 2, nil, nil)
	res, err := RetryFetch(sim, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Attempts != 3 || !res.Retried {
		t.Fatalf("expected 3 attempts with retry, got %+v", res)
	}
	if sim.Calls() != 3 {
		t.Fatalf("expected 3 provider calls, got %d", sim.Calls())
	}
}

func TestTransientExhaustsAttempts(t *testing.T) {
	sim := New(ModeTransient, 5, nil, nil)
	if _, err := RetryFetch(sim, 2, 0); err == nil {
		t.Fatal("expected error when retries are exhausted")
	}
}

func TestSampleModeCarriesAliases(t *testing.T) {
	aliases := []term.Alias{{ConceptID: "c1", Module: "m", Language: "en", Surface: "X"}}
	sim := New(ModeSample, 0, aliases, nil)
	res, err := RetryFetch(sim, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Empty || len(res.Response.Aliases) != 1 {
		t.Fatalf("sample mode should return aliases: %+v", res)
	}
}
