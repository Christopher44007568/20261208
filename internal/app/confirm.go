package app

import (
	"context"
	"errors"
	"net/http"

	"download-intent-confirmer/internal/intent"
)

// ConfirmRequest is the confirmation payload. Revision is the version the
// dialog was rendered from; the server rejects stale revisions with 409
// instead of choosing a version.
type ConfirmRequest struct {
	Revision       int64  `json:"revision"`
	Remember       bool   `json:"remember"`
	IdempotencyKey string `json:"idempotencyKey"`
	BrowserReferer string `json:"browserReferer"`
}

// ConfirmResult returns the single task produced (or reused).
type ConfirmResult struct {
	Task    *intent.DownloadTask `json:"task"`
	Intent  *intent.Intent       `json:"intent"`
	Grant   *intent.Grant        `json:"grant,omitempty"`
	Deduped bool                 `json:"deduped"`
}

// Confirm runs the full authorization path: optimistic revision check,
// fresh source re-verification, session grant binding, and exactly-once task
// creation per intent.
func (s *Service) Confirm(ctx context.Context, sessionID, intentID string, req ConfirmRequest) (*ConfirmResult, *intent.AppError) {
	if _, appErr := s.ownedIntent(sessionID, intentID); appErr != nil {
		return nil, appErr
	}

	current, revErr := s.Reg.CheckRevision(intentID, req.Revision)
	if revErr != nil {
		var revisionConflict *intent.RevisionConflict
		if errors.As(revErr, &revisionConflict) {
			s.Audit(sessionID, "revision_conflict", "warn",
				"确认被拒绝：客户端版本与服务端当前版本不一致，未选择任何版本",
				map[string]any{
					"intentId": intentID, "yourRevision": revisionConflict.YourRevision,
					"currentRevision": revisionConflict.CurrentRevision,
				})
			return nil, revisionConflict.AsAppError()
		}
		if appErr, ok := revErr.(*intent.AppError); ok {
			return nil, appErr
		}
		return nil, intent.NewError(intent.CodeInvalidState, "版本校验失败", revErr.Error(), http.StatusConflict)
	}

	latest, err := s.Mock.MetaAs(ctx, current.Current().Snapshot.LinkID, req.BrowserReferer,
		"confirmer:confirm-recheck")
	if err != nil {
		s.Audit(sessionID, "confirm_recheck_failed", "error", "确认前重新核验来源失败："+err.Message,
			map[string]any{"intentId": intentID, "code": err.Code, "reason": err.Reason})
		return nil, err
	}

	if latest.Fingerprint() != current.Current().Fingerprint {
		return s.handleSourceChanged(ctx, sessionID, current, latest)
	}

	var grant *intent.Grant
	if req.Remember {
		grant = s.Grants.Remember(sessionID, current.Current().Snapshot)
		s.Audit(sessionID, "grant_remembered", "info",
			"用户选择在本次会话记住该属性组合的授权",
			map[string]any{"grantId": grant.ID, "fingerprint": grant.Fingerprint, "linkId": current.LinkID})
	} else {
		grant = s.Grants.ActiveFor(sessionID, current.Current().Snapshot)
	}

	task, reused := s.Tasks.Start(current, req.IdempotencyKey)
	updated, _ := s.Reg.MarkState(intentID, intent.StateConfirmed, task.ID)

	s.Audit(sessionID, "download_task_created", "info",
		"下载任务已创建；同一意图的重复点击只返回同一任务",
		map[string]any{
			"taskId": task.ID, "intentId": intentID, "reused": reused,
			"idempotencyKey": req.IdempotencyKey, "fingerprint": task.Fingerprint,
		})
	return &ConfirmResult{Task: task, Intent: updated, Grant: grant, Deduped: reused}, nil
}

func (s *Service) handleSourceChanged(ctx context.Context, sessionID string, current *intent.Intent, latest *intent.Snapshot) (*ConfirmResult, *intent.AppError) {
	invalidated := s.Grants.InvalidateLinkGrants(sessionID, current.LinkID, latest.Fingerprint(),
		"确认前核验发现来源属性变化，旧会话授权绑定的指纹已不匹配")
	if current.TempTokenID != "" {
		if releaseErr := s.Mock.ReleaseToken(ctx, current.TempTokenID, "来源变化：旧临时下载地址释放"); releaseErr != nil {
			s.Audit(sessionID, "temp_release_failed", "error",
				"来源变化后释放旧临时地址失败："+releaseErr.Message,
				map[string]any{"tokenId": current.TempTokenID, "reason": releaseErr.Reason})
		}
	}
	_, _ = s.Reg.MarkState(current.ID, intent.StateConflict, "")
	s.Audit(sessionID, "source_changed", "warn",
		"来源信息在确认前变化：旧授权失效、旧临时地址释放，要求按新版本显式确认",
		map[string]any{
			"intentId": current.ID, "yourRevision": current.Revision,
			"latestMockRevision": latest.Revision, "invalidatedGrants": len(invalidated),
			"newFingerprint": latest.Fingerprint(),
		})
	appErr := intent.NewError(intent.CodeSourceChanged,
		"链接来源信息已变化，旧授权与旧版本失效",
		"重新核验发现最终域名/类型/大小/来源链与确认框展示的不一致；旧会话授权已失效、旧临时地址已释放，请查看最新来源链后重新确认",
		http.StatusConflict,
	).WithDetails(map[string]any{
		"yourRevision":           current.Revision,
		"latestMockRevision":     latest.Revision,
		"yourFingerprint":        current.Current().Fingerprint,
		"latestSnapshot":         latest,
		"invalidatedGrants":      len(invalidated),
		"requiresExplicitChoice": true,
	})
	return nil, appErr
}

// CancelResult reports the released temporary address.
type CancelResult struct {
	Intent          *intent.Intent `json:"intent"`
	Released        bool           `json:"released"`
	AlreadyCanceled bool           `json:"alreadyCanceled"`
	TokenID         string         `json:"tokenId,omitempty"`
}

// Cancel releases the temporary download address BEFORE marking the intent
// canceled, so a canceled dialog never leaves a live download entry.
func (s *Service) Cancel(ctx context.Context, sessionID, intentID, reason string) (*CancelResult, *intent.AppError) {
	current, appErr := s.ownedIntent(sessionID, intentID)
	if appErr != nil {
		return nil, appErr
	}
	if current.State == intent.StateConfirmed {
		return nil, intent.NewError(intent.CodeInvalidState, "下载意图已确认",
			"下载任务已经创建，不能取消确认；如需停止请在下载任务中处理", http.StatusConflict)
	}
	if current.State == intent.StateCanceled {
		if current.TempTokenID != "" {
			_ = s.Mock.ReleaseToken(ctx, current.TempTokenID, "重复取消：确保临时地址已释放")
		}
		return &CancelResult{Intent: current, Released: true, AlreadyCanceled: true, TokenID: current.TempTokenID}, nil
	}
	if reason == "" {
		reason = "用户在下载意图确认框点击取消，释放临时下载地址"
	}
	if current.TempTokenID != "" {
		if err := s.Mock.ReleaseToken(ctx, current.TempTokenID, reason); err != nil {
			s.Audit(sessionID, "cancel_release_failed", "error",
				"取消时释放临时地址失败，保留确认框以便重试："+err.Message,
				map[string]any{"intentId": intentID, "tokenId": current.TempTokenID, "reason": err.Reason})
			return nil, err
		}
	}
	updated, _ := s.Reg.MarkState(intentID, intent.StateCanceled, "")
	s.Audit(sessionID, "intent_canceled", "info",
		"用户取消确认，临时下载地址已释放，未创建下载任务",
		map[string]any{"intentId": intentID, "tokenId": current.TempTokenID})
	return &CancelResult{Intent: updated, Released: true, TokenID: current.TempTokenID}, nil
}

func (s *Service) ownedIntent(sessionID, intentID string) (*intent.Intent, *intent.AppError) {
	current, ok := s.Reg.Get(intentID)
	if !ok || current.SessionID != sessionID {
		return nil, intent.NewError(intent.CodeNotFound, "下载意图不存在",
			"意图 ID 无效或不属于当前会话", http.StatusNotFound)
	}
	return current, nil
}
