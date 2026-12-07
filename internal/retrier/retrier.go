package retrier

import (
	"context"
	"errors"
	"math/rand"
	"strconv"
	"time"
)

// Policy configures bounded exponential backoff.
type Policy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	// Retryable decides whether an error is worth another attempt.
	Retryable func(error) bool
	// Sleep is overridable in tests; defaults to time.Sleep.
	Sleep func(time.Duration)
}

// ErrExhausted wraps the last error when every attempt fails.
var ErrExhausted = errors.New("retry attempts exhausted")

// DefaultRetryable retries transport-level and 5xx/429 errors.
func DefaultRetryable(err error) bool {
	if err == nil {
		return false
	}
	var statusErr *StatusError
	if errors.As(err, &statusErr) {
		return statusErr.Status == 429 || statusErr.Status >= 500
	}
	return true
}

// StatusError carries an HTTP failure status through the retry decision.
type StatusError struct {
	Status int
}

func (e *StatusError) Error() string {
	return "mock API returned status " + strconv.Itoa(e.Status)
}

// Do executes op until it succeeds, the context is canceled, or attempts run
// out. Each retry uses jittered exponential backoff.
func Do(ctx context.Context, p Policy, op func(ctx context.Context, attempt int) error) error {
	if p.MaxAttempts < 1 {
		p.MaxAttempts = 1
	}
	sleep := p.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	retryable := p.Retryable
	if retryable == nil {
		retryable = DefaultRetryable
	}

	var lastErr error
	for attempt := 1; attempt <= p.MaxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := op(ctx, attempt)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt == p.MaxAttempts || !retryable(err) {
			break
		}
		delay := backoff(p.BaseDelay, p.MaxDelay, attempt-1)
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			sleep(delay)
		}
	}
	return errors.Join(ErrExhausted, lastErr)
}

func backoff(base, max time.Duration, n int) time.Duration {
	if base <= 0 {
		base = 50 * time.Millisecond
	}
	d := base << n
	if d <= 0 || (max > 0 && d > max) {
		d = max
	}
	if d <= 0 {
		d = base
	}
	jitter := time.Duration(rand.Int63n(int64(d)/2 + 1))
	return d/2 + jitter
}
