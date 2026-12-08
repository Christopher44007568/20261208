package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"download-intent-confirmer/internal/intent"
	"download-intent-confirmer/internal/mockapi"
)

// AuditEvent is an append-only record of the confirmer's safety decisions.
type AuditEvent struct {
	ID        string         `json:"id"`
	At        time.Time      `json:"at"`
	SessionID string         `json:"sessionId,omitempty"`
	Kind      string         `json:"kind"`
	Level     string         `json:"level"` // info | warn | error
	Message   string         `json:"message"`
	Details   map[string]any `json:"details,omitempty"`
}

// Service wires the mock API client to the versioned intent registry,
// session grant store and idempotent task manager.
type Service struct {
	Mock   *mockapi.Client
	Store  *mockapi.Store
	Reg    *intent.Registry
	Grants *intent.GrantStore
	Tasks  *intent.TaskManager

	auditMu sync.Mutex
	audit   []AuditEvent
	seq     int64
	now     func() time.Time
}

func NewService(mockClient *mockapi.Client, mockStore *mockapi.Store) *Service {
	return &Service{
		Mock:   mockClient,
		Store:  mockStore,
		Reg:    intent.NewRegistry(),
		Grants: intent.NewGrantStore(),
		Tasks:  intent.NewTaskManager(),
		now:    time.Now,
	}
}

func (s *Service) Audit(sessionID, kind, level, message string, details map[string]any) AuditEvent {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	s.seq++
	event := AuditEvent{
		ID:        "aud-" + itoa(s.seq),
		At:        s.now(),
		SessionID: sessionID,
		Kind:      kind,
		Level:     level,
		Message:   message,
		Details:   details,
	}
	s.audit = append(s.audit, event)
	return event
}

// AuditList returns events, newest first.
func (s *Service) AuditList(sessionID string) []AuditEvent {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	out := make([]AuditEvent, 0, len(s.audit))
	for i := len(s.audit) - 1; i >= 0; i-- {
		if sessionID == "" || s.audit[i].SessionID == sessionID {
			out = append(out, s.audit[i])
		}
	}
	return out
}

// NewSessionID creates an opaque session identifier.
func NewSessionID() string {
	raw := make([]byte, 12)
	_, _ = rand.Read(raw)
	return "ses-" + hex.EncodeToString(raw)
}

// PrepareResult is the dialog payload.
type PrepareResult struct {
	Intent           *intent.Intent     `json:"intent"`
	Revision         int64              `json:"revision"`
	Snapshot         intent.Snapshot    `json:"snapshot"`
	Fingerprint      string             `json:"fingerprint"`
	FingerprintShort string             `json:"fingerprintShort"`
	Remembered       *intent.Grant      `json:"remembered,omitempty"`
	Temp             *mockapi.TempToken `json:"temp,omitempty"`
	Deduped          bool               `json:"deduped"`
}

// Prepare opens (or resumes the existing) confirmation intent for a link.
// It fetches the final metadata from the Go mock API — which records the
// request source — and mints the temporary download address that cancel
// will release.
func (s *Service) Prepare(ctx context.Context, sessionID, linkID, browserReferer string) (*PrepareResult, *intent.AppError) {
	if linkID == "" {
		return nil, intent.NewError(intent.CodeBadRequest, "缺少链接 ID", "prepare 请求必须包含 linkId", 400)
	}

	if existing, ok := s.Reg.OpenFor(sessionID, linkID); ok {
		result := s.buildPrepareResult(existing, true, nil)
		result.Remembered = s.Grants.ActiveFor(sessionID, existing.Current().Snapshot)
		s.Audit(sessionID, "intent_resume", "info",
			"恢复进行中的下载意图，复用既有版本与临时地址",
			map[string]any{"intentId": existing.ID, "revision": existing.Revision, "linkId": linkID})
		return result, nil
	}

	snapshot, appErr := s.Mock.Meta(ctx, linkID, browserReferer)
	if appErr != nil {
		s.Audit(sessionID, "prepare_failed", "error", "获取下载元数据失败："+appErr.Message,
			map[string]any{"linkId": linkID, "code": appErr.Code, "reason": appErr.Reason})
		return nil, appErr
	}

	token, appErr := s.Mock.MintToken(ctx, linkID, snapshot.Revision, "confirmer:prepare")
	if appErr != nil {
		s.Audit(sessionID, "token_mint_failed", "error", "签发临时下载地址失败："+appErr.Message,
			map[string]any{"linkId": linkID, "code": appErr.Code, "reason": appErr.Reason})
		return nil, appErr
	}

	created, isNew := s.Reg.CreateOpen(sessionID, linkID, token.ID, token.URL, *snapshot, "prepare")
	if !isNew {
		// A concurrent prepare won the race; release the orphan token and
		// return the shared intent so no duplicate entry survives.
		_ = s.Mock.ReleaseToken(ctx, token.ID, "并发 prepare 去重：释放多余临时地址")
		return s.buildPrepareResult(created, true, nil), nil
	}

	remembered := s.Grants.ActiveFor(sessionID, *snapshot)
	s.Audit(sessionID, "intent_prepared", "info",
		"已生成下载意图并展示域名、类型、大小与来源链",
		map[string]any{
			"intentId": created.ID, "revision": created.Revision, "linkId": linkID,
			"domain": snapshot.Domain, "mime": snapshot.MIME, "sizeBytes": snapshot.SizeBytes,
			"chainHops": len(snapshot.SourceChain), "fingerprint": snapshot.Fingerprint(),
			"tempTokenId": token.ID, "remembered": remembered != nil,
		})
	result := s.buildPrepareResult(created, false, token)
	result.Remembered = remembered
	return result, nil
}

func (s *Service) buildPrepareResult(current *intent.Intent, deduped bool, token *mockapi.TempToken) *PrepareResult {
	version := current.Current()
	result := &PrepareResult{
		Intent:           current,
		Revision:         current.Revision,
		Snapshot:         version.Snapshot,
		Fingerprint:      version.Fingerprint,
		FingerprintShort: intent.FingerprintShort(version.Fingerprint),
		Deduped:          deduped,
	}
	if token != nil {
		result.Temp = token
	}
	return result
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
