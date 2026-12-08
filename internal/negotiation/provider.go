package negotiation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type Provider interface {
	Call(ctx context.Context, call ProviderCall) (ProviderResponse, error)
}

type scriptState struct {
	Calls  int
	Active int
}

type ScriptedProvider struct {
	mu         sync.Mutex
	config     ScenarioConfig
	states     map[string]*scriptState
	active     int
	maxActive  int
	totalCalls int
	now        func() time.Time
	sleep      func(context.Context, time.Duration) error
}

func NewScriptedProvider(config ScenarioConfig) *ScriptedProvider {
	if config.Mode == "" {
		config.Mode = ScenarioOK
	}
	if config.Mode == ScenarioFailTimes && config.FailTimes <= 0 {
		config.FailTimes = 1
	}
	return &ScriptedProvider{
		config: config,
		states: make(map[string]*scriptState),
		now:    time.Now,
		sleep:  sleepWithContext,
	}
}

func (p *ScriptedProvider) SetScenario(config ScenarioConfig) {
	if config.Mode == "" {
		config.Mode = ScenarioOK
	}
	if config.Mode == ScenarioFailTimes && config.FailTimes <= 0 {
		config.FailTimes = 1
	}
	p.mu.Lock()
	p.config = config
	p.mu.Unlock()
}

func (p *ScriptedProvider) Scenario() ScenarioConfig {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.config
}

func (p *ScriptedProvider) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.states = make(map[string]*scriptState)
	p.active = 0
	p.maxActive = 0
	p.totalCalls = 0
	p.config = ScenarioConfig{Mode: ScenarioOK}
}

func (p *ScriptedProvider) ConcurrencySnapshot() (active int, maxActive int, totalCalls int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.active, p.maxActive, p.totalCalls
}

func (p *ScriptedProvider) Call(ctx context.Context, call ProviderCall) (ProviderResponse, error) {
	requestID := call.Request.ID
	p.mu.Lock()
	state := p.states[requestID]
	if state == nil {
		state = &scriptState{}
		p.states[requestID] = state
	}
	state.Calls++
	state.Active++
	p.active++
	p.totalCalls++
	if p.active > p.maxActive {
		p.maxActive = p.active
	}
	config := p.config
	callNumber := state.Calls
	delay := time.Duration(config.DelayMS) * time.Millisecond
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		state.Active--
		p.active--
		p.mu.Unlock()
	}()

	if delay > 0 {
		if err := p.sleep(ctx, delay); err != nil {
			return ProviderResponse{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return ProviderResponse{}, err
	}

	switch config.Mode {
	case ScenarioFailOnce:
		if callNumber == 1 {
			return ProviderResponse{}, &ProviderError{Code: CodeProviderRetryable, Message: "simulated transient clipboard gateway failure", Retryable: true}
		}
	case ScenarioFailTimes:
		if callNumber <= config.FailTimes {
			return ProviderResponse{}, &ProviderError{Code: CodeProviderRetryable, Message: fmt.Sprintf("simulated failure %d/%d", callNumber, config.FailTimes), Retryable: true}
		}
	case ScenarioFailAlways, ScenarioTimeout:
		return ProviderResponse{}, &ProviderError{Code: CodeProviderRetryable, Message: "simulated clipboard gateway unavailable", Retryable: true}
	case ScenarioPermanent:
		return ProviderResponse{}, &ProviderError{Code: CodeProviderPermanent, Message: "requested clipboard format is rejected by gateway", Retryable: false}
	case ScenarioConcurrency:
		if delay == 0 {
			if err := p.sleep(ctx, 15*time.Millisecond); err != nil {
				return ProviderResponse{}, err
			}
		}
	}

	items, checksum, err := p.buildItems(call, callNumber)
	if err != nil {
		return ProviderResponse{}, err
	}
	return ProviderResponse{Items: items, Provider: "go-clipboard-negotiator", Checksum: checksum}, nil
}

func (p *ScriptedProvider) buildItems(call ProviderCall, callNumber int) ([]ClipItem, string, error) {
	request := call.Request
	if request.Direction == DirectionCopy {
		items := make([]ClipItem, 0, len(call.Items))
		for _, item := range call.Items {
			format, ok := NormalizeFormat(item.Format)
			if !ok {
				return nil, "", &ProviderError{Code: CodeInvalidRequest, Message: "invalid item format", Retryable: false}
			}
			item.Format = format
			items = append(items, item)
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Format < items[j].Format })
		return items, checksumItems(request.ID, items), nil
	}

	items := make([]ClipItem, 0, len(request.Formats))
	for _, format := range request.Formats {
		items = append(items, ClipItem{Format: format, Data: sampleReadData(request, format, callNumber)})
	}
	return items, checksumItems(request.ID, items), nil
}

func sampleReadData(request *Request, format string, callNumber int) string {
	switch format {
	case "text/plain":
		return fmt.Sprintf("跨 iframe 剪贴板协商数据源\nrequestId=%s\nclassKey=%s\nattempt=%d\nsource=%s\ntarget=%s\n",
			request.ID, request.ClassKey, callNumber, request.Source.Label, request.Target.Label)
	case "text/html":
		return fmt.Sprintf("<section data-clip-request=%q><h2>Go 剪贴板数据源</h2><p>请求身份：<code>%s</code></p><p>来源：%s → 目标：%s</p><p>第 %d 次提供结果</p></section>",
			request.ID, request.ID, escapeHTML(request.Source.Label), escapeHTML(request.Target.Label), callNumber)
	case "application/json":
		payload := map[string]any{
			"requestId": request.ID,
			"classKey":  request.ClassKey,
			"source":    request.Source,
			"target":    request.Target,
			"attempt":   callNumber,
			"clipboard": map[string]string{"format": format, "value": "confirmed-remote-clipboard-payload"},
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		return string(raw)
	default:
		payload := map[string]any{
			"requestId": request.ID,
			"format":    format,
			"attempt":   callNumber,
			"notice":    "deterministic Go clipboard payload for the negotiated custom format",
		}
		raw, _ := json.Marshal(payload)
		return string(raw)
	}
}

func checksumItems(requestID string, items []ClipItem) string {
	h := sha256.New()
	_, _ = h.Write([]byte(requestID))
	for _, item := range items {
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(item.Format))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(item.Data))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func escapeHTML(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return replacer.Replace(value)
}

func sleepWithContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
