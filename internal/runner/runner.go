package runner

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

const (
	Service         = "popover-compat-console"
	Version         = "1.0.0"
	ContractVersion = "2026-12-08.1"
)

type Capabilities struct {
	NativePopover  bool `json:"nativePopover"`
	CSSAnchor      bool `json:"cssAnchor"`
	VisualViewport bool `json:"visualViewport"`
}

type Observation struct {
	Opened         bool   `json:"opened"`
	FocusInside    bool   `json:"focusInside"`
	FocusReturned  bool   `json:"focusReturned"`
	StatePreserved bool   `json:"statePreserved"`
	Repositioned   bool   `json:"repositioned"`
	FallbackUsed   bool   `json:"fallbackUsed"`
	Failure        string `json:"failure,omitempty"`
}

type TestRequest struct {
	RequestID    string       `json:"requestId,omitempty"`
	Strategy     string       `json:"strategy"`
	Scenario     string       `json:"scenario,omitempty"`
	Capabilities Capabilities `json:"capabilities"`
	Observation  Observation  `json:"observation"`
}

type Check struct {
	Key    string `json:"key"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type TestResult struct {
	Service               string    `json:"service"`
	ContractVersion       string    `json:"contractVersion"`
	Version               string    `json:"version"`
	Event                 string    `json:"event"`
	RequestID             string    `json:"requestId"`
	Attempt               int       `json:"attempt"`
	Strategy              string    `json:"strategy"`
	EffectiveStrategy     string    `json:"effectiveStrategy"`
	Scenario              string    `json:"scenario"`
	Status                string    `json:"status"`
	OK                    bool      `json:"ok"`
	Retryable             bool      `json:"retryable"`
	Capability            string    `json:"capability"`
	CapabilitySupported   bool      `json:"capabilitySupported"`
	FallbackUsed          bool      `json:"fallbackUsed"`
	FocusReturned         bool      `json:"focusReturned"`
	StatePreserved        bool      `json:"statePreserved"`
	Repositioned          bool      `json:"repositioned"`
	UnsupportedCapability string    `json:"unsupportedCapability,omitempty"`
	Message               string    `json:"message"`
	Checks                []Check   `json:"checks"`
	CreatedAt             time.Time `json:"createdAt"`
}

type Runner struct {
	mu       sync.Mutex
	attempts map[string]int
	history  []TestResult
}

func New() *Runner {
	return &Runner{attempts: make(map[string]int)}
}

func NewRequestID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return "req-" + hex.EncodeToString(b[:])
}

func validStrategy(s string) bool {
	return s == "native" || s == "anchor" || s == "measure" || s == "auto"
}

func capabilityFor(strategy string) (name string, supported bool) {
	switch strategy {
	case "native":
		return "native-popover", false
	case "anchor":
		return "css-anchor-positioning", false
	case "measure":
		return "measurement-fallback", true
	default:
		return "progressive-enhancement", true
	}
}

func effectiveStrategy(req TestRequest) (string, string, bool, string) {
	name, _ := capabilityFor(req.Strategy)
	switch req.Strategy {
	case "native":
		if req.Capabilities.NativePopover {
			return "native", name, true, ""
		}
		return "measure", name, false, "原生 Popover API 不可用"
	case "anchor":
		if req.Capabilities.CSSAnchor {
			return "anchor", name, true, ""
		}
		return "measure", name, false, "CSS 锚点定位不可用"
	default:
		return req.Strategy, name, true, ""
	}
}

func buildChecks(req TestRequest, effective string, supported bool) []Check {
	checks := []Check{}
	if !supported {
		checks = append(checks, Check{
			Key: "capability", Status: "unsupported",
			Detail: "当前浏览器缺少该能力，已自动切换测量回退",
		})
	} else {
		checks = append(checks, Check{
			Key: "capability", Status: "passed",
			Detail: "当前浏览器支持该策略",
		})
	}
	checks = append(checks,
		Check{Key: "open", Status: boolStatus(req.Observation.Opened), Detail: "菜单可打开"},
		Check{Key: "keyboard_focus", Status: boolStatus(req.Observation.FocusInside), Detail: "打开后焦点进入菜单"},
		Check{Key: "focus_return", Status: boolStatus(req.Observation.FocusReturned), Detail: "关闭后焦点回到触发项"},
		Check{Key: "state_sync", Status: boolStatus(req.Observation.StatePreserved), Detail: "切换策略保持草稿与选择"},
		Check{Key: "reposition", Status: boolStatus(req.Observation.Repositioned), Detail: "滚动或缩放后重新定位"},
	)
	if effective == req.Strategy {
		checks = append(checks, Check{Key: "effective_strategy", Status: "passed", Detail: effective})
	} else {
		checks = append(checks, Check{Key: "effective_strategy", Status: "degraded", Detail: "自动回退到 " + effective})
	}
	return checks
}

func boolStatus(ok bool) string {
	if ok {
		return "passed"
	}
	return "failed"
}
