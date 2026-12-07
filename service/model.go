package main

// Field names and values mirror docs/CONTRACT.md and the browser-side
// schema.js exactly, so records cross the JS/Go boundary without renaming.

const schemaVersion = 1

type Location struct {
	File     any    `json:"file"`
	Line     any    `json:"line"`
	Column   any    `json:"column"`
	Function any    `json:"function"`
	Hash     string `json:"hash"`
}

// Diagnostic is the agreed per-listener record emitted by the local service.
// Unknown values stay null/zero instead of being replaced with fake data.
type Diagnostic struct {
	AttributionKey  string   `json:"attributionKey"`
	PhysicalKey     string   `json:"physicalKey"`
	TaskID          string   `json:"taskId"`
	InstanceID      string   `json:"instanceId"`
	UnloadPhase     string   `json:"unloadPhase"`
	TargetType      string   `json:"targetType"`
	TargetID        *string  `json:"targetId"`
	WorkerID        *string  `json:"workerId"`
	EventType       string   `json:"eventType"`
	ListenerKey     string   `json:"listenerKey"`
	Capture         bool     `json:"capture"`
	Location        Location `json:"location"`
	Status          string   `json:"status"`
	OccurrenceCount int      `json:"occurrenceCount"`
	RemainingOwners int      `json:"remainingOwners"`
	FirstSeenAt     string   `json:"firstSeenAt"`
	LastSeenAt      string   `json:"lastSeenAt"`
}

type IngestEnvelope struct {
	SchemaVersion int          `json:"schemaVersion"`
	GeneratedAt   string       `json:"generatedAt"`
	Diagnostics   []Diagnostic `json:"diagnostics"`
}

type IngestReport struct {
	Received   int      `json:"received"`
	Upserted   int      `json:"upserted"`
	Created    int      `json:"created"`
	Updated    int      `json:"updated"`
	Rejected   int      `json:"rejected"`
	Errors     []string `json:"errors"`
	ReceivedAt string   `json:"receivedAt"`
}

type QueueStatus struct {
	Processed   int `json:"processed"`
	Recoverable int `json:"recoverable"`
	Invalid     int `json:"invalid"`
	Stale       int `json:"stale"`
}

type RecoverableItem struct {
	Record map[string]any `json:"record"`
	Reason string         `json:"reason"`
	Code   string         `json:"code"`
	At     string         `json:"at"`
}

var requiredDiagnosticFields = []string{
	"attributionKey",
	"taskId",
	"instanceId",
	"unloadPhase",
	"targetType",
	"eventType",
	"listenerKey",
	"location",
	"status",
}

var allowedTargetTypes = map[string]bool{
	"window":   true,
	"document": true,
	"element":  true,
	"worker":   true,
}

var allowedStatuses = map[string]bool{
	"active":            true,
	"cleaned":           true,
	"retained":          true,
	"worker-terminated": true,
}
