package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	errValidation = errors.New("validation failed")
	errDependency = errors.New("dependency missing")
)

type Store struct {
	mu           sync.RWMutex
	diagnostics  map[string]Diagnostic
	recoverable  []RecoverableItem
	invalid      []RecoverableItem
	stale        []RecoverableItem
	processed    int
	snapshotPath string
}

func NewStore(snapshotPath string) *Store {
	store := &Store{
		diagnostics:  map[string]Diagnostic{},
		snapshotPath: snapshotPath,
	}
	store.loadSnapshot()
	return store
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func validateDiagnostic(diagnostic Diagnostic) error {
	missing := []string{}
	values := map[string]string{
		"attributionKey": diagnostic.AttributionKey,
		"taskId":         diagnostic.TaskID,
		"instanceId":     diagnostic.InstanceID,
		"unloadPhase":    diagnostic.UnloadPhase,
		"targetType":     diagnostic.TargetType,
		"eventType":      diagnostic.EventType,
		"listenerKey":    diagnostic.ListenerKey,
		"status":         diagnostic.Status,
	}
	for _, field := range requiredDiagnosticFields {
		if field == "location" {
			if diagnostic.Location.Hash == "" {
				missing = append(missing, "location.hash")
			}
			continue
		}
		if strings.TrimSpace(values[field]) == "" {
			missing = append(missing, field)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: missing fields %s", errValidation, strings.Join(missing, ", "))
	}
	if !allowedTargetTypes[diagnostic.TargetType] {
		return fmt.Errorf("%w: unknown targetType %q", errValidation, diagnostic.TargetType)
	}
	if !allowedStatuses[diagnostic.Status] {
		return fmt.Errorf("%w: unknown status %q", errValidation, diagnostic.Status)
	}
	return nil
}

// Ingest upserts by attributionKey: repeated mounts/re-runs update the same
// record instead of accumulating duplicate diagnostics.
func (s *Store) Ingest(envelope IngestEnvelope) IngestReport {
	s.mu.Lock()
	defer s.mu.Unlock()

	report := IngestReport{Received: len(envelope.Diagnostics), ReceivedAt: nowUTC()}
	for _, diagnostic := range envelope.Diagnostics {
		if err := validateDiagnostic(diagnostic); err != nil {
			report.Rejected++
			report.Errors = append(report.Errors, err.Error())
			s.invalid = append(s.invalid, RecoverableItem{
				Record: toMap(diagnostic),
				Reason: err.Error(),
				Code:   "AUDIT_VALIDATION_FAILED",
				At:     nowUTC(),
			})
			continue
		}
		if _, exists := s.diagnostics[diagnostic.AttributionKey]; exists {
			report.Updated++
		} else {
			report.Created++
		}
		// Never fabricate data: missing optional IDs stay nil through merge.
		s.diagnostics[diagnostic.AttributionKey] = diagnostic
		s.processed++
		report.Upserted++
	}
	s.persistSnapshotLocked()
	return report
}

// EnqueueRecoverable stores records whose dependencies are not satisfied yet.
func (s *Store) EnqueueRecoverable(item RecoverableItem, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item.At = nowUTC()
	switch kind {
	case "stale":
		s.stale = append(s.stale, item)
	case "invalid":
		s.invalid = append(s.invalid, item)
	default:
		s.recoverable = append(s.recoverable, item)
	}
}

func (s *Store) List(filterStatus, filterTask string) []Diagnostic {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Diagnostic, 0, len(s.diagnostics))
	for _, diagnostic := range s.diagnostics {
		if filterStatus != "" && diagnostic.Status != filterStatus {
			continue
		}
		if filterTask != "" && diagnostic.TaskID != filterTask {
			continue
		}
		out = append(out, diagnostic)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].AttributionKey < out[j].AttributionKey
	})
	return out
}

func (s *Store) QueueStatus() QueueStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return QueueStatus{
		Processed:   s.processed,
		Recoverable: len(s.recoverable),
		Invalid:     len(s.invalid),
		Stale:       len(s.stale),
	}
}

func (s *Store) Queue(kind string) []RecoverableItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	switch kind {
	case "stale":
		return append([]RecoverableItem(nil), s.stale...)
	case "invalid":
		return append([]RecoverableItem(nil), s.invalid...)
	default:
		return append([]RecoverableItem(nil), s.recoverable...)
	}
}

type snapshotFile struct {
	SchemaVersion int          `json:"schemaVersion"`
	Diagnostics   []Diagnostic `json:"diagnostics"`
}

func (s *Store) persistSnapshotLocked() {
	if s.snapshotPath == "" {
		return
	}
	payload := snapshotFile{SchemaVersion: schemaVersion}
	for _, diagnostic := range s.diagnostics {
		payload.Diagnostics = append(payload.Diagnostics, diagnostic)
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.snapshotPath, raw, 0o644)
}

func (s *Store) loadSnapshot() {
	if s.snapshotPath == "" {
		return
	}
	raw, err := os.ReadFile(s.snapshotPath)
	if err != nil {
		return
	}
	var payload snapshotFile
	if json.Unmarshal(raw, &payload) != nil {
		return
	}
	for _, diagnostic := range payload.Diagnostics {
		s.diagnostics[diagnostic.AttributionKey] = diagnostic
		s.processed++
	}
}

func toMap(diagnostic Diagnostic) map[string]any {
	raw, _ := json.Marshal(diagnostic)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}
