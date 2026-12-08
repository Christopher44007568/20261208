package negotiation

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func (m *Manager) Execute(id string, input ExecuteInput) (*Request, error) {
	request, err := m.require(id)
	if err != nil {
		return nil, err
	}
	request.mu.Lock()
	if request.Status == StatusSucceeded {
		clone := request.cloneLocked()
		request.mu.Unlock()
		return clone, nil
	}
	if request.Status == StatusRunning {
		request.mu.Unlock()
		return nil, NewAPIError(CodeAlreadyRunning, "request is already executing")
	}
	if request.Status != StatusCreated {
		request.mu.Unlock()
		return nil, NewAPIError(CodeTerminal, "only a confirmed created request can be executed")
	}

	items, err := validateExecutionItems(request, input.Items)
	if err != nil {
		request.mu.Unlock()
		return nil, err
	}
	request.Items = items
	request.Status = StatusRunning
	request.Failure = nil
	now := m.clock()
	request.UpdatedAt = now
	request.Events = append(request.Events, Event{At: now, Type: "execution_started", Message: "user confirmation accepted; data is now eligible for transfer"})
	ctx, cancel := context.WithCancel(context.Background())
	request.cancel = cancel
	clone := request.cloneLocked()
	request.mu.Unlock()

	go m.run(request.ID, ctx)
	return clone, nil
}

func (m *Manager) Retry(id string) (*Request, error) {
	request, err := m.require(id)
	if err != nil {
		return nil, err
	}
	request.mu.Lock()
	if request.Status == StatusSucceeded {
		clone := request.cloneLocked()
		request.mu.Unlock()
		return clone, nil
	}
	if request.Status == StatusRunning {
		request.mu.Unlock()
		return nil, NewAPIError(CodeAlreadyRunning, "request is already executing")
	}
	if request.Status != StatusFailed {
		request.mu.Unlock()
		return nil, NewAPIError(CodeTerminal, "only a failed request can be retried with the same identity")
	}
	if request.cancel != nil {
		request.cancel()
	}
	request.Status = StatusRunning
	request.Failure = nil
	now := m.clock()
	request.UpdatedAt = now
	request.Events = append(request.Events, Event{At: now, Type: "retry_started", Message: "retrying the same request identity; no new consent identity is created"})
	ctx, cancel := context.WithCancel(context.Background())
	request.cancel = cancel
	clone := request.cloneLocked()
	request.mu.Unlock()

	go m.run(request.ID, ctx)
	return clone, nil
}

func validateExecutionItems(request *Request, input []ClipItem) ([]ClipItem, error) {
	if request.Direction != DirectionCopy {
		return nil, nil
	}
	if len(input) == 0 {
		return nil, NewAPIError(CodeInvalidRequest, "copy execution requires clipboard items")
	}
	allowed := make(map[string]struct{}, len(request.Formats))
	for _, format := range request.Formats {
		allowed[format] = struct{}{}
	}
	items := make([]ClipItem, 0, len(input))
	for _, item := range input {
		format, ok := NormalizeFormat(item.Format)
		if !ok {
			return nil, NewAPIError(CodeInvalidRequest, fmt.Sprintf("invalid item format %q", item.Format))
		}
		if _, ok := allowed[format]; !ok {
			return nil, NewAPIError(CodeInvalidRequest, fmt.Sprintf("format %s is not bound to this request", format))
		}
		if len(item.Data) > 8<<20 {
			return nil, NewAPIError(CodeInvalidRequest, "clipboard item exceeds 8 MiB")
		}
		item.Format = format
		items = append(items, item)
	}
	return items, nil
}

func (m *Manager) run(id string, ctx context.Context) {
	request, err := m.require(id)
	if err != nil {
		return
	}

	select {
	case m.sem <- struct{}{}:
		defer func() { <-m.sem }()
	case <-ctx.Done():
		m.markCanceled(id, "canceled before provider slot")
		return
	}

	for attempt := 1; attempt <= request.MaxAttempts; attempt++ {
		if ctx.Err() != nil {
			m.markCanceled(id, "canceled before attempt")
			return
		}

		request.mu.Lock()
		if request.Status == StatusCanceled {
			request.mu.Unlock()
			return
		}
		request.Attempts++
		totalAttempt := request.Attempts
		items := cloneItems(request.Items)
		now := m.clock()
		request.UpdatedAt = now
		request.Events = append(request.Events, Event{At: now, Type: "provider_attempt", Attempt: attempt, Message: fmt.Sprintf("provider attempt %d of %d", attempt, request.MaxAttempts)})
		request.mu.Unlock()

		response, callErr := m.provider.Call(ctx, ProviderCall{Request: request, Attempt: attempt, Items: items})
		if callErr == nil {
			m.markSucceeded(id, totalAttempt, response)
			return
		}
		if ctx.Err() != nil || errors.Is(callErr, context.Canceled) || errors.Is(callErr, context.DeadlineExceeded) {
			m.markCanceled(id, "request context canceled during provider call")
			return
		}

		providerFailure := &ProviderError{Code: CodeProviderRetryable, Message: callErr.Error(), Retryable: true}
		var typed *ProviderError
		if errors.As(callErr, &typed) {
			providerFailure = typed
		}

		request.mu.Lock()
		if request.Status == StatusCanceled {
			request.mu.Unlock()
			return
		}
		now = m.clock()
		request.Failure = &Failure{
			Code: providerFailure.Code, Message: providerFailure.Message,
			Retryable: providerFailure.Retryable, Attempt: totalAttempt, At: now,
		}
		request.UpdatedAt = now
		request.Events = append(request.Events, Event{At: now, Type: "provider_failure", Attempt: totalAttempt, Message: providerFailure.Message})
		shouldRetry := providerFailure.Retryable && attempt < request.MaxAttempts
		if !shouldRetry {
			request.Status = StatusFailed
			request.Events = append(request.Events, Event{At: now, Type: "request_failed", Message: "retry budget exhausted or error is permanent"})
			request.mu.Unlock()
			return
		}
		request.mu.Unlock()

		delay := m.backoff(attempt)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			m.markCanceled(id, "canceled during retry backoff")
			return
		case <-timer.C:
		}
	}
}

func (m *Manager) backoff(attempt int) time.Duration {
	delay := m.baseDelay << (attempt - 1)
	if delay <= 0 || delay > m.maxDelay {
		return m.maxDelay
	}
	return delay
}

func (m *Manager) markSucceeded(id string, attempts int, response ProviderResponse) {
	request, err := m.require(id)
	if err != nil {
		return
	}
	request.mu.Lock()
	defer request.mu.Unlock()
	if request.Status == StatusCanceled {
		return
	}
	now := m.clock()
	request.Status = StatusSucceeded
	request.Failure = nil
	request.UpdatedAt = now
	request.Result = &Result{
		Items: cloneItems(response.Items), ReceiptID: "rcpt_" + id[min(len(id), 12):],
		Provider: response.Provider, Attempts: attempts, Checksum: response.Checksum, CompletedAt: now,
	}
	request.Events = append(request.Events, Event{At: now, Type: "request_succeeded", Attempt: attempts, Message: "confirmed clipboard payload processed without duplicate identity"})
}

func (m *Manager) markCanceled(id, reason string) {
	request, err := m.require(id)
	if err != nil {
		return
	}
	request.mu.Lock()
	defer request.mu.Unlock()
	if request.Status == StatusSucceeded || request.Status == StatusFailed || request.Status == StatusDenied {
		return
	}
	now := m.clock()
	request.Status = StatusCanceled
	request.CancelReason = reason
	request.UpdatedAt = now
	request.Events = append(request.Events, Event{At: now, Type: "canceled", Message: reason})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
