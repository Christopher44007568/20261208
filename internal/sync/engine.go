// Package sync executes bilingual content sync runs against the mock upstream.
//
// Identity semantics:
//   - Items are keyed by stable concept CID plus a hash of their current text.
//   - A CID+hash already successfully checkpointed is skipped on later runs,
//     so the second execution avoids completed items.
//   - A changed text under the same CID is a new content version and is
//     processed again (mirrors "source changed again reopens the review").
//   - Mock failures are deterministic and traceable; fail-once injection
//     fails only the first attempt of a given CID+hash.
package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"bilingualsync/internal/model"
	"bilingualsync/internal/store"
)

// SentinelMarker in submitted text forces a deterministic content rejection.
const SentinelMarker = "[[MOCK_FAIL]]"

// Mock error codes.
const (
	CodeAlreadyCompleted = "ALREADY_COMPLETED"
	CodeInjectedTimeout  = "MOCK_TRANSLATE_TIMEOUT"
	CodeItemInjected     = "MOCK_ITEM_FAILURE"
	CodeContentRejected  = "MOCK_CONTENT_REJECTED"
	CodeEmptyItems       = "SYNC_ITEMS_EMPTY"
	CodeUnknownCID       = "UNKNOWN_CID"
)

// ErrEmptyItems is returned when a sync run carries no concepts.
var ErrEmptyItems = errors.New(CodeEmptyItems + ": sync request has no items")

// ContentHash returns the stable hash of a concept's bilingual content.
// The canonical framing includes the CID so hash collisions across concepts
// cannot confuse checkpoints.
func ContentHash(item model.SyncItem) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%d", item.CID, item.Zh, item.En, item.Rev)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Result is the outcome of one executed run (the persisted Run plus the
// records produced during this call).
type Result struct {
	Run model.Run `json:"run"`
}

// Engine runs syncs against a Store.
type Engine struct {
	Store *store.Store
}

// New creates an Engine.
func New(st *store.Store) *Engine { return &Engine{Store: st} }

// Execute processes every item in request order and returns the completed run.
// It never returns a transport-style error for per-item mock failures: those
// are recorded as failed ItemRecords so success and failure are both
// traceable inside the same bilingual sync.
func (e *Engine) Execute(req model.SyncRequest) (*model.Run, error) {
	if len(req.Items) == 0 {
		return nil, ErrEmptyItems
	}
	if req.Mode == "" {
		req.Mode = "filtered-changes"
	}
	if req.Filter == "" {
		req.Filter = "changed"
	}

	run := e.Store.BeginRun(req, len(req.Items))

	for _, item := range req.Items {
		rec := e.processItem(run, req, item)
		e.Store.AppendItem(run, rec)
	}

	e.Store.FinishRun(run)
	finished := e.Store.Runs()[len(e.Store.Runs())-1]
	return &finished, nil
}

func (e *Engine) processItem(run model.Run, req model.SyncRequest, item model.SyncItem) model.ItemRecord {
	hash := ContentHash(item)
	base := model.ItemRecord{
		CID:         item.CID,
		ContentHash: hash,
		Rev:         item.Rev,
		Trigger:     req.Source.Trigger,
	}

	// 1) Completed-version checkpoint => skip, never reprocess.
	if cp, ok := e.Store.Checkpoint(item.CID); ok && cp.ContentHash == hash {
		base.Status = model.StatusSkipped
		base.Code = CodeAlreadyCompleted
		base.Message = fmt.Sprintf("概念 %s 已在 %s 成功同步（%s），本次执行避开已完成项",
			item.CID, cp.RunID, cp.UpstreamID)
		base.Attempt = checkpointAttempt(cp)
		base.DurationMS = 1
		return base
	}

	attempt := e.Store.PriorFailedAttempts(item.CID, hash) + 1
	base.Attempt = attempt

	start := time.Now()
	failCode, failMsg := e.decideFailure(req, item, hash, attempt)
	elapsed := time.Since(start).Milliseconds()
	if elapsed < 1 {
		elapsed = 1
	}
	base.DurationMS = elapsed

	if failCode != "" {
		base.Status = model.StatusFailed
		base.Code = failCode
		base.Message = failMsg
		return base
	}

	// 2) Mock upstream success: allocate a deterministic upstream id and
	// checkpoint this exact content version.
	upstreamID := fmt.Sprintf("UP-%04d-%s", run.Seq, item.CID)
	base.Status = model.StatusSuccess
	base.UpstreamID = upstreamID
	base.Message = fmt.Sprintf("双语内容已同步到 Mock 上游（%s，第 %d 次尝试）", upstreamID, attempt)
	e.Store.SaveCheckpoint(model.Checkpoint{
		CID:         item.CID,
		ContentHash: hash,
		RunID:       run.ID,
		UpstreamID:  upstreamID,
	})
	return base
}

// decideFailure applies the deterministic mock failure rules. An empty code
// means the item succeeds.
func (e *Engine) decideFailure(req model.SyncRequest, item model.SyncItem, hash string, attempt int) (string, string) {
	if item.MockFail {
		return CodeItemInjected, fmt.Sprintf("概念 %s 被请求显式标记为模拟失败（mockFail=true）", item.CID)
	}
	if containsSentinel(item) {
		return CodeContentRejected, fmt.Sprintf("概念 %s 文本包含模拟失败标记 %s，Mock 上游拒绝同步", item.CID, SentinelMarker)
	}
	if req.Chaos != nil && req.Chaos.Enabled && chaosTargets(req.Chaos, item.CID) {
		code := req.Chaos.Code
		if code == "" {
			code = CodeInjectedTimeout
		}
		if req.Chaos.FailOnce {
			// Fail only the first attempt of this exact content version;
			// the retry in the next run then succeeds deterministically.
			if attempt == 1 {
				return code, fmt.Sprintf("概念 %s 命中故障注入（%s，仅首次尝试失败）：模拟翻译上游超时", item.CID, code)
			}
			return "", ""
		}
		return code, fmt.Sprintf("概念 %s 命中故障注入（%s）：模拟翻译上游超时", item.CID, code)
	}
	return "", ""
}

func chaosTargets(cfg *model.ChaosConfig, cid string) bool {
	for _, target := range cfg.FailCIDs {
		if target == cid || target == "*" {
			return true
		}
	}
	return false
}

func containsSentinel(item model.SyncItem) bool {
	return indexOf(item.Zh, SentinelMarker) >= 0 || indexOf(item.En, SentinelMarker) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func checkpointAttempt(cp model.Checkpoint) int {
	if cp.Attempts <= 0 {
		return 1
	}
	return cp.Attempts
}
