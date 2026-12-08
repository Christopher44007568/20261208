package negotiation

import (
	"context"
	"sync"
	"time"
)

const ProtocolVersion = "clip-negotiation/v1"

type Direction string

const (
	DirectionCopy Direction = "copy"
	DirectionRead Direction = "read"
)

type Status string

const (
	StatusCreated   Status = "created"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCanceled  Status = "canceled"
	StatusDenied    Status = "denied"
)

type RegionKind string

const (
	RegionClipboard RegionKind = "clipboard"
	RegionFrame     RegionKind = "frame"
)

type Region struct {
	ID     string     `json:"id"`
	Label  string     `json:"label"`
	Origin string     `json:"origin"`
	Kind   RegionKind `json:"kind"`
}

type ClipItem struct {
	Format   string `json:"format"`
	Data     string `json:"data,omitempty"`
	Encoding string `json:"encoding,omitempty"`
}

type ErrorCode string

const (
	CodeInvalidRequest     ErrorCode = "invalid_request"
	CodeIdentityConflict   ErrorCode = "identity_conflict"
	CodeNotFound           ErrorCode = "not_found"
	CodeTerminal           ErrorCode = "terminal_state"
	CodeAlreadyRunning     ErrorCode = "already_running"
	CodeCanceled           ErrorCode = "canceled"
	CodeProviderRetryable  ErrorCode = "provider_retryable"
	CodeProviderPermanent  ErrorCode = "provider_permanent"
	CodeBackendUnavailable ErrorCode = "backend_unavailable"
)

type APIError struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
}

func (e *APIError) Error() string { return string(e.Code) + ": " + e.Message }

func NewAPIError(code ErrorCode, message string) *APIError {
	return &APIError{Code: code, Message: message}
}

type Event struct {
	At      time.Time `json:"at"`
	Type    string    `json:"type"`
	Attempt int       `json:"attempt,omitempty"`
	Message string    `json:"message"`
}

type Result struct {
	Items       []ClipItem `json:"items"`
	ReceiptID   string     `json:"receiptId"`
	Provider    string     `json:"provider"`
	Attempts    int        `json:"attempts"`
	Checksum    string     `json:"checksum,omitempty"`
	CompletedAt time.Time  `json:"completedAt"`
}

type Failure struct {
	Code      ErrorCode `json:"code"`
	Message   string    `json:"message"`
	Retryable bool      `json:"retryable"`
	Attempt   int       `json:"attempt"`
	At        time.Time `json:"at"`
}

type Request struct {
	ID               string     `json:"requestId"`
	HostSessionID    string     `json:"hostSessionId"`
	PluginInstanceID string     `json:"pluginInstanceId"`
	Source           Region     `json:"source"`
	Target           Region     `json:"target"`
	Direction        Direction  `json:"direction"`
	Formats          []string   `json:"formats"`
	ClassKey         string     `json:"classKey"`
	Automatic        bool       `json:"automatic"`
	Status           Status     `json:"status"`
	Attempts         int        `json:"attempts"`
	MaxAttempts      int        `json:"maxAttempts"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	Events           []Event    `json:"events"`
	Result           *Result    `json:"result,omitempty"`
	Failure          *Failure   `json:"failure,omitempty"`
	Items            []ClipItem `json:"items,omitempty"`
	CancelReason     string     `json:"cancelReason,omitempty"`

	mu     *sync.Mutex        `json:"-"`
	cancel context.CancelFunc `json:"-"`
}

type CreateInput struct {
	ID               string    `json:"requestId"`
	HostSessionID    string    `json:"hostSessionId"`
	PluginInstanceID string    `json:"pluginInstanceId"`
	Source           Region    `json:"source"`
	Target           Region    `json:"target"`
	Direction        Direction `json:"direction"`
	Formats          []string  `json:"formats"`
	Automatic        bool      `json:"automatic"`
	MaxAttempts      int       `json:"maxAttempts"`
}

type ExecuteInput struct {
	Items []ClipItem `json:"items"`
}

type Snapshot struct {
	Request *Request `json:"request"`
}

type ProviderCall struct {
	Request *Request
	Attempt int
	Items   []ClipItem
}

type ProviderResponse struct {
	Items    []ClipItem
	Provider string
	Checksum string
}

type ProviderError struct {
	Code      ErrorCode
	Message   string
	Retryable bool
}

func (e *ProviderError) Error() string { return e.Message }

type ScenarioMode string

const (
	ScenarioOK          ScenarioMode = "ok"
	ScenarioFailOnce    ScenarioMode = "fail-once"
	ScenarioFailTimes   ScenarioMode = "fail-times"
	ScenarioFailAlways  ScenarioMode = "fail-always"
	ScenarioTimeout     ScenarioMode = "timeout"
	ScenarioPermanent   ScenarioMode = "permanent"
	ScenarioConcurrency ScenarioMode = "concurrency"
)

type ScenarioConfig struct {
	Mode      ScenarioMode `json:"mode"`
	FailTimes int          `json:"failTimes"`
	DelayMS   int          `json:"delayMs"`
}
