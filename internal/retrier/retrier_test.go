package retrier

import (
	"context"
	"errors"
	"testing"
	"time"
)

func noSleep(time.Duration) {}

func TestRetriesUntilSuccess(t *testing.T) {
	attempts := 0
	err := Do(context.Background(), Policy{
		MaxAttempts: 5,
		BaseDelay:   time.Millisecond,
		Sleep:       noSleep,
	}, func(_ context.Context, _ int) error {
		attempts++
		if attempts < 3 {
			return errors.New("transient")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts=%d want 3", attempts)
	}
}

func TestExhaustion(t *testing.T) {
	attempts := 0
	err := Do(context.Background(), Policy{
		MaxAttempts: 3,
		BaseDelay:   time.Millisecond,
		Sleep:       noSleep,
	}, func(_ context.Context, _ int) error {
		attempts++
		return errors.New("boom")
	})
	if !errors.Is(err, ErrExhausted) {
		t.Fatalf("err=%v want ErrExhausted", err)
	}
	if attempts != 3 {
		t.Fatalf("attempts=%d want 3", attempts)
	}
}

func TestNonRetryableStopsImmediately(t *testing.T) {
	attempts := 0
	permanent := &StatusError{Status: 400}
	err := Do(context.Background(), Policy{
		MaxAttempts: 4,
		BaseDelay:   time.Millisecond,
		Sleep:       noSleep,
		Retryable: func(err error) bool {
			var se *StatusError
			return errors.As(err, &se) && (se.Status == 429 || se.Status >= 500)
		},
	}, func(_ context.Context, _ int) error {
		attempts++
		return permanent
	})
	if !errors.Is(err, ErrExhausted) {
		t.Fatalf("err=%v want ErrExhausted", err)
	}
	if attempts != 1 {
		t.Fatalf("attempts=%d want 1", attempts)
	}
}

func TestContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Do(ctx, Policy{MaxAttempts: 3, Sleep: noSleep},
		func(_ context.Context, _ int) error { return errors.New("x") })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
}
