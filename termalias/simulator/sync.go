package simulator

import (
	"errors"
	"fmt"
	"time"
)

// ErrPlaceholderRejected is returned when a caller asks for authoritative
// data but the interface only has a placeholder payload.
var ErrPlaceholderRejected = errors.New("placeholder response must not be treated as a final answer")

// SyncResult summarizes a local sync attempt.
type SyncResult struct {
	Attempts int      `json:"attempts"`
	Retried  bool     `json:"retried"`
	Empty    bool     `json:"empty"`
	Warnings []string `json:"warnings"`
	Response Response `json:"response"`
}

// RetryFetch calls the provider, retrying transient failures with linear
// backoff. It works fully offline against the simulator.
func RetryFetch(p Provider, maxAttempts int, backoff time.Duration) (SyncResult, error) {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	res := SyncResult{}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		res.Attempts = attempt
		resp, err := p.FetchConflicts()
		if err == nil {
			res.Response = resp
			res.Empty = resp.Empty
			res.Retried = attempt > 1
			if resp.Placeholder {
				res.Warnings = append(res.Warnings,
					"response is a placeholder sample; not authoritative")
			}
			return res, nil
		}
		lastErr = err
		if !errors.Is(err, ErrTransient) || attempt == maxAttempts {
			break
		}
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("attempt %d failed: %v; retrying locally", attempt, err))
		time.Sleep(backoff)
	}
	return res, fmt.Errorf("fetch failed after %d attempts: %w", res.Attempts, lastErr)
}

// RequireAuthoritative refuses placeholder payloads so callers cannot
// accidentally persist demo data as the final conflict set.
func RequireAuthoritative(res SyncResult) (SyncResult, error) {
	if IsPlaceholder(res.Response) {
		return res, fmt.Errorf("%w (source=%s)", ErrPlaceholderRejected, res.Response.Source)
	}
	return res, nil
}
