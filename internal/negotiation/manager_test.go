package negotiation

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func testManager(t *testing.T, provider Provider, options ...Option) *Manager {
	t.Helper()
	options = append([]Option{WithRetryBackoff(time.Millisecond, 10*time.Millisecond), WithDefaultMaxAttempts(3)}, options...)
	return NewManager(provider, options...)
}

func validCreate(id string) CreateInput {
	return CreateInput{
		ID:               id,
		HostSessionID:    "host-session-test",
		PluginInstanceID: "plugin-instance-test",
		Source:           Region{ID: "source-report", Label: "报表来源插件", Origin: "http://127.0.0.1:18090", Kind: RegionFrame},
		Target:           Region{ID: "target-editor", Label: "目标编辑器", Origin: "http://127.0.0.1:18090", Kind: RegionFrame},
		Direction:        DirectionRead,
		Formats:          []string{"text/plain"},
	}
}

func waitForStatus(t *testing.T, manager *Manager, id string, wanted Status) *Request {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		request, err := manager.Get(id)
		if err != nil {
			t.Fatalf("get request: %v", err)
		}
		if request.Status == wanted {
			return request
		}
		if request.Status == StatusFailed || request.Status == StatusCanceled || request.Status == StatusDenied {
			t.Fatalf("request %s reached %s: %+v", id, request.Status, request.Failure)
		}
		time.Sleep(2 * time.Millisecond)
	}
	request, _ := manager.Get(id)
	t.Fatalf("timed out waiting for %s; current=%s failure=%+v", wanted, request.Status, request.Failure)
	return nil
}

func TestCreateBindsIdentityAndRejectsConflict(t *testing.T) {
	manager := testManager(t, NewScriptedProvider(ScenarioConfig{Mode: ScenarioOK}))
	input := validCreate("req_identity_1")
	created, err := manager.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	if created.ClassKey == "" || created.Status != StatusCreated {
		t.Fatalf("unexpected created request: %+v", created)
	}

	again, err := manager.Create(input)
	if err != nil {
		t.Fatalf("same identity should be idempotent: %v", err)
	}
	if again.ID != created.ID {
		t.Fatal("idempotent create returned a different id")
	}

	conflicting := input
	conflicting.Source.ID = "another-source"
	if _, err := manager.Create(conflicting); err == nil {
		t.Fatal("expected identity conflict for different source binding")
	} else {
		var apiError *APIError
		if !errors.As(err, &apiError) || apiError.Code != CodeIdentityConflict {
			t.Fatalf("expected identity_conflict API error, got %v", err)
		}
	}

	invalid := input
	invalid.ID = "req_invalid_format"
	invalid.Formats = []string{"not-a-mime"}
	if _, err := manager.Create(invalid); err == nil {
		t.Fatal("expected invalid format error")
	}
}

func TestReadFailOnceRetriesSameIdentityAndReturnsPayload(t *testing.T) {
	provider := NewScriptedProvider(ScenarioConfig{Mode: ScenarioFailOnce})
	manager := testManager(t, provider)
	created, err := manager.Create(validCreate("req_retry_once"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Execute(created.ID, ExecuteInput{}); err != nil {
		t.Fatal(err)
	}
	finished := waitForStatus(t, manager, created.ID, StatusSucceeded)
	if finished.Attempts != 2 {
		t.Fatalf("expected two provider calls after one transient failure, got %d", finished.Attempts)
	}
	if len(finished.Result.Items) != 1 || finished.Result.Items[0].Format != "text/plain" {
		t.Fatalf("unexpected result: %+v", finished.Result)
	}
	if active, maxActive, total := provider.ConcurrencySnapshot(); total != 2 || active != 0 || maxActive > 1 {
		t.Fatalf("provider calls=%d active=%d max=%d", total, active, maxActive)
	}
}

func TestCopyExecutionValidatesBoundFormatsAndStoresConfirmedItems(t *testing.T) {
	manager := testManager(t, NewScriptedProvider(ScenarioConfig{Mode: ScenarioOK}))
	input := validCreate("req_copy")
	input.Direction = DirectionCopy
	input.Formats = []string{"text/plain"}
	created, err := manager.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Execute(created.ID, ExecuteInput{Items: []ClipItem{{Format: "text/html", Data: "<p>wrong</p>"}}}); err == nil {
		t.Fatal("expected unbound format to be rejected")
	}
	if _, err := manager.Execute(created.ID, ExecuteInput{Items: []ClipItem{{Format: "text/plain", Data: "confirmed copy"}}}); err != nil {
		t.Fatal(err)
	}
	finished := waitForStatus(t, manager, created.ID, StatusSucceeded)
	if finished.Result.Items[0].Data != "confirmed copy" {
		t.Fatalf("copy payload not preserved: %+v", finished.Result.Items)
	}
}

func TestCancelRevokesRunningRequest(t *testing.T) {
	provider := NewScriptedProvider(ScenarioConfig{Mode: ScenarioTimeout, DelayMS: 250})
	manager := testManager(t, provider)
	created, err := manager.Create(validCreate("req_cancel"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Execute(created.ID, ExecuteInput{}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		current, _ := manager.Get(created.ID)
		if current.Status == StatusRunning {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := manager.Cancel(created.ID, "plugin destroyed"); err != nil {
		t.Fatal(err)
	}
	finished := waitForStatus(t, manager, created.ID, StatusCanceled)
	if finished.Result != nil {
		t.Fatal("canceled request must not produce a result")
	}
}

func TestPermanentFailureThenManualRetryUsesSameIdentity(t *testing.T) {
	provider := NewScriptedProvider(ScenarioConfig{Mode: ScenarioPermanent})
	manager := testManager(t, provider, WithDefaultMaxAttempts(1))
	created, err := manager.Create(validCreate("req_manual_retry"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Execute(created.ID, ExecuteInput{}); err != nil {
		t.Fatal(err)
	}
	failed := waitForStatus(t, manager, created.ID, StatusFailed)
	if failed.Failure == nil || failed.Failure.Retryable {
		t.Fatalf("expected permanent failure, got %+v", failed.Failure)
	}

	manager.SetScenario(ScenarioConfig{Mode: ScenarioOK})
	if _, err := manager.Retry(created.ID); err != nil {
		t.Fatal(err)
	}
	finished := waitForStatus(t, manager, created.ID, StatusSucceeded)
	if finished.ID != created.ID || finished.Result == nil {
		t.Fatalf("retry must preserve request identity and return result: %+v", finished)
	}
	if _, _, total := provider.ConcurrencySnapshot(); total != 2 {
		t.Fatalf("expected one permanent call plus one retry call, got %d", total)
	}
}

func TestConcurrentRequestsAreIsolatedByIdentity(t *testing.T) {
	provider := NewScriptedProvider(ScenarioConfig{Mode: ScenarioFailTimes, FailTimes: 1})
	manager := testManager(t, provider, WithConcurrency(32))
	const count = 12
	var wg sync.WaitGroup
	errs := make(chan error, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			id := "req_concurrent_" + string(rune('a'+index))
			input := validCreate(id)
			input.PluginInstanceID = "plugin-concurrent"
			created, err := manager.Create(input)
			if err != nil {
				errs <- err
				return
			}
			if _, err := manager.Execute(created.ID, ExecuteInput{}); err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}

	for i := 0; i < count; i++ {
		id := "req_concurrent_" + string(rune('a'+i))
		finished := waitForStatus(t, manager, id, StatusSucceeded)
		if finished.Attempts != 2 {
			t.Fatalf("%s expected isolated fail-then-success attempts=2, got %d", id, finished.Attempts)
		}
	}
	_, maxActive, total := provider.ConcurrencySnapshot()
	if total != count*2 {
		t.Fatalf("expected %d provider calls, got %d", count*2, total)
	}
	if maxActive < 2 {
		t.Fatalf("expected concurrent provider activity to overlap, maxActive=%d", maxActive)
	}
}

type blockingProvider struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *blockingProvider) Call(ctx context.Context, call ProviderCall) (ProviderResponse, error) {
	p.once.Do(func() { close(p.started) })
	select {
	case <-p.release:
		return ProviderResponse{Items: []ClipItem{{Format: call.Request.Formats[0], Data: "late"}}, Provider: "blocking"}, nil
	case <-ctx.Done():
		return ProviderResponse{}, ctx.Err()
	}
}

func TestCancelDoesNotOverwriteSuccessAfterCancellation(t *testing.T) {
	provider := &blockingProvider{started: make(chan struct{}), release: make(chan struct{})}
	manager := testManager(t, provider)
	created, err := manager.Create(validCreate("req_race_cancel"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Execute(created.ID, ExecuteInput{}); err != nil {
		t.Fatal(err)
	}
	<-provider.started
	if _, err := manager.Cancel(created.ID, "destroy"); err != nil {
		t.Fatal(err)
	}
	close(provider.release)
	finished := waitForStatus(t, manager, created.ID, StatusCanceled)
	if finished.Result != nil {
		t.Fatal("late provider success must not overwrite cancellation")
	}
}
