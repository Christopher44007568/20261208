package app

import (
	"context"
	"io"
	"net/http"

	"download-intent-confirmer/internal/intent"
	"download-intent-confirmer/internal/mockapi"
)

// GetIntent returns the current intent for the session (resume after filter
// changes or after a conflict).
func (s *Service) GetIntent(sessionID, intentID string) (*intent.Intent, *intent.AppError) {
	return s.ownedIntent(sessionID, intentID)
}

// Refresh re-fetches the latest source snapshot, replaces the temporary
// address (releasing the old one), appends a new intent revision and
// invalidates grants bound to changed attributes.
func (s *Service) Refresh(ctx context.Context, sessionID, intentID, source string) (*PrepareResult, *intent.AppError) {
	current, appErr := s.ownedIntent(sessionID, intentID)
	if appErr != nil {
		return nil, appErr
	}
	if source == "" {
		source = "refresh"
	}
	latest, err := s.Mock.MetaAs(ctx, current.LinkID, "", "confirmer:refresh")
	if err != nil {
		s.Audit(sessionID, "refresh_failed", "error", "刷新来源信息失败："+err.Message,
			map[string]any{"intentId": intentID, "code": err.Code})
		return nil, err
	}
	changed := latest.Fingerprint() != current.Current().Fingerprint

	if current.TempTokenID != "" {
		if releaseErr := s.Mock.ReleaseToken(ctx, current.TempTokenID, "来源版本刷新：旧临时地址释放"); releaseErr != nil {
			return nil, releaseErr
		}
	}
	token, err := s.Mock.MintToken(ctx, current.LinkID, latest.Revision, "confirmer:refresh")
	if err != nil {
		return nil, err
	}
	updated, regErr := s.Reg.Advance(intentID, token.ID, token.URL, *latest, source)
	if regErr != nil {
		return nil, regErr
	}

	var invalidated []*intent.Grant
	if changed {
		invalidated = s.Grants.InvalidateLinkGrants(sessionID, current.LinkID, latest.Fingerprint(),
			"来源刷新后属性组合变化，旧会话授权失效")
	}
	remembered := s.Grants.ActiveFor(sessionID, *latest)
	result := s.buildPrepareResult(updated, false, token)
	result.Remembered = remembered
	s.Audit(sessionID, "intent_refreshed", "info", "已按最新来源重建确认版本与临时地址",
		map[string]any{
			"intentId": intentID, "newRevision": updated.Revision, "changed": changed,
			"invalidatedGrants": len(invalidated), "source": source,
		})
	return result, nil
}

// ConcurrentBump deterministically simulates another client committing a new
// source version while this dialog is open: it switches the mock into the
// source-changed scenario and advances the intent revision out of band. The
// stale dialog's next confirm then receives an explicit version conflict.
func (s *Service) ConcurrentBump(ctx context.Context, sessionID, intentID string) (*PrepareResult, *intent.AppError) {
	current, appErr := s.ownedIntent(sessionID, intentID)
	if appErr != nil {
		return nil, appErr
	}
	if _, err := s.Mock.SetScenario(ctx, mockapi.Scenario{
		Mode:         mockapi.ScenarioSourceChanged,
		TargetLinkID: current.LinkID,
	}); err != nil {
		return nil, err
	}
	result, err := s.Refresh(ctx, sessionID, intentID, "concurrent")
	if err != nil {
		return nil, err
	}
	s.Audit(sessionID, "concurrent_version_bump", "warn",
		"检测到并发来源版本提交：旧确认版本保留为冲突版本，等待用户显式选择",
		map[string]any{"intentId": intentID, "currentRevision": result.Revision, "linkId": current.LinkID})
	return result, nil
}

// OpenDownload resolves a task and opens its mock temporary address for
// streaming. The caller (HTTP handler) copies the body and reports completion.
func (s *Service) OpenDownload(sessionID, taskID string) (*intent.DownloadTask, *http.Response, *intent.AppError) {
	task, ok := s.Tasks.Get(taskID)
	if !ok || task.SessionID != sessionID {
		return nil, nil, intent.NewError(intent.CodeTaskNotFound, "下载任务不存在",
			"任务 ID 无效或不属于当前会话", http.StatusNotFound)
	}
	s.Tasks.UpdateStatus(taskID, intent.TaskStreaming, "", "")

	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		s.Mock.TokenURL(task.TempURL), nil)
	if err != nil {
		s.Tasks.UpdateStatus(taskID, intent.TaskFailed, intent.CodeTempUnavailable, err.Error())
		return nil, nil, intent.NewError(intent.CodeTempUnavailable, "打开临时下载地址失败", err.Error(), 502)
	}
	response, err := s.Mock.HTTP.Do(request)
	if err != nil {
		s.Tasks.UpdateStatus(taskID, intent.TaskFailed, intent.CodeUpstreamFailure, err.Error())
		return nil, nil, intent.NewError(intent.CodeUpstreamFailure, "无法连接下载 Mock API", err.Error(), 502)
	}
	if response.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
		response.Body.Close()
		reason := string(body)
		s.Tasks.UpdateStatus(taskID, intent.TaskFailed, intent.CodeTempUnavailable, reason)
		return nil, nil, intent.NewError(intent.CodeTempUnavailable,
			"临时下载地址不可用（HTTP "+itoa(int64(response.StatusCode))+"）",
			"临时地址可能已随取消释放或已过期；请重新发起下载确认。上游响应："+reason, response.StatusCode)
	}
	return task, response, nil
}

// CompleteDownload marks a task finished after a successful stream.
func (s *Service) CompleteDownload(taskID string) {
	s.Tasks.UpdateStatus(taskID, intent.TaskCompleted, "", "")
}

// FailDownload marks a task failed after a stream error.
func (s *Service) FailDownload(taskID, reason string) {
	s.Tasks.UpdateStatus(taskID, intent.TaskFailed, intent.CodeUpstreamFailure, reason)
}
