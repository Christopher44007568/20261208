package mockapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"download-intent-confirmer/internal/intent"
)

// Client calls the Go mock API over real HTTP so every call is recorded by
// the mock's source-request log. BaseURL is the mock/origin base, e.g.
// http://127.0.0.1:8080 (the mock routes are mounted under /mockapi).
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 15 * time.Second},
	}
}

// Meta fetches the current verified snapshot for a link. The source header
// identifies the confirmer backend; browserReferer forwards the page the
// user clicked from.
func (c *Client) Meta(ctx context.Context, linkID, browserReferer string) (*intent.Snapshot, *intent.AppError) {
	return c.MetaAs(ctx, linkID, browserReferer, "confirmer:prepare")
}

// MetaAs is Meta with an explicit request-source label (prepare, confirm
// re-check, refresh).
func (c *Client) MetaAs(ctx context.Context, linkID, browserReferer, source string) (*intent.Snapshot, *intent.AppError) {
	var snapshot intent.Snapshot
	err := c.do(ctx, http.MethodGet, "/mockapi/links/"+linkID+"/meta", nil, &snapshot, source, browserReferer)
	if err != nil {
		return nil, err
	}
	return &snapshot, nil
}

// MintToken requests a temporary download address bound to a revision.
func (c *Client) MintToken(ctx context.Context, linkID string, revision int64, source string) (*TempToken, *intent.AppError) {
	var response struct {
		Token *TempToken `json:"token"`
	}
	body := map[string]any{"linkId": linkID, "revision": revision}
	if err := c.do(ctx, http.MethodPost, "/mockapi/downloads/tokens", body, &response, source, ""); err != nil {
		return nil, err
	}
	return response.Token, nil
}

// ReleaseToken revokes a temporary address after cancel or version replace.
func (c *Client) ReleaseToken(ctx context.Context, tokenID, reason string) *intent.AppError {
	body := map[string]any{"reason": reason}
	return c.do(ctx, http.MethodPost, "/mockapi/tokens/"+tokenID+"/release", body, nil,
		"confirmer:cancel", "")
}

// SetScenario drives deterministic failure / source-change drills.
func (c *Client) SetScenario(ctx context.Context, scenario Scenario) (*Scenario, *intent.AppError) {
	var updated Scenario
	if err := c.do(ctx, http.MethodPost, "/mockapi/scenario", scenario, &updated,
		"confirmer:drill", ""); err != nil {
		return nil, err
	}
	return &updated, nil
}

// ResetScenario restores normal mock behavior.
func (c *Client) ResetScenario(ctx context.Context) *intent.AppError {
	return c.do(ctx, http.MethodPost, "/mockapi/scenario/reset", nil, nil,
		"confirmer:drill", "")
}

// TokenURL returns the absolute URL of a temporary address for streaming.
func (c *Client) TokenURL(tokenPath string) string {
	if strings.HasPrefix(tokenPath, "http://") || strings.HasPrefix(tokenPath, "https://") {
		return tokenPath
	}
	return c.BaseURL + tokenPath
}

func (c *Client) do(ctx context.Context, method, requestPath string, body any, out any, source, browserReferer string) *intent.AppError {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return intent.NewError(intent.CodeBadRequest, "mock 请求序列化失败", err.Error(), 500)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+requestPath, reader)
	if err != nil {
		return intent.NewError(intent.CodeBadRequest, "构造 mock 请求失败", err.Error(), 500)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set(HeaderRequestSource, source)
	if browserReferer != "" {
		req.Header.Set(HeaderBrowserReferer, browserReferer)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return intent.NewError(intent.CodeUpstreamFailure, "无法连接下载 Mock API",
			"网络请求失败："+err.Error(), http.StatusBadGateway)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		var envelope errorEnvelope
		if json.Unmarshal(raw, &envelope) == nil && envelope.Error.Code != "" {
			appErr := intent.NewError(envelope.Error.Code, envelope.Error.Message,
				envelope.Error.Reason, resp.StatusCode)
			appErr.Details = envelope.Error.Details
			return appErr
		}
		return intent.NewError(intent.CodeUpstreamFailure, "Mock API 返回异常状态",
			fmt.Sprintf("HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(raw))), resp.StatusCode)
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return intent.NewError(intent.CodeUpstreamFailure, "Mock 响应解析失败", err.Error(), 502)
		}
	}
	return nil
}
