package mockapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"download-intent-confirmer/internal/intent"
)

type errorEnvelope struct {
	Error errorPayload `json:"error"`
}

type errorPayload struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Reason  string         `json:"reason"`
	Details map[string]any `json:"details,omitempty"`
}

func serveTokenContent(w http.ResponseWriter, r *http.Request, store *Store) {
	token, ok := store.TokenByValue(r.PathValue("value"))
	if !ok {
		writeAppError(w, intent.NewError(intent.CodeTempUnavailable, "临时下载地址不存在",
			"链接令牌无效或从未签发；请回到下载确认流程重新发起", http.StatusNotFound))
		return
	}
	if token.Released {
		reason := token.ReleaseReason
		if reason == "" {
			reason = "用户取消了下载意图，临时地址已被释放"
		}
		writeAppError(w, intent.NewError(intent.CodeTempUnavailable, "临时下载入口已释放",
			reason+"；该地址不可再访问，也不会留下可用下载入口", http.StatusGone).WithDetails(
			map[string]any{"tokenId": token.ID, "releasedAt": token.ReleasedAt}))
		return
	}
	if store.now().After(token.ExpiresAt) {
		writeAppError(w, intent.NewError(intent.CodeTempUnavailable, "临时下载地址已过期",
			"临时令牌超过有效期（10 分钟），请重新确认下载意图", http.StatusGone))
		return
	}
	snap := token.Snapshot
	w.Header().Set("Content-Type", snap.MIME)
	w.Header().Set("Content-Length", strconv.FormatInt(snap.SizeBytes, 10))
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+sanitizeFilename(snap.Title, snap.Ext)+`"`)
	w.Header().Set("X-Mock-Token-Id", token.ID)
	w.Header().Set("X-Mock-Revision", formatSeq(token.Revision))
	w.WriteHeader(http.StatusOK)
	_, _ = io.CopyN(w, &repeatingReader{block: mockPayloadBlock}, snap.SizeBytes)
}

var mockPayloadBlock = []byte("download-intent-mock-payload|0123456789ABCDEF|")

type repeatingReader struct {
	block []byte
	pos   int
}

func (r *repeatingReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	n := 0
	for n < len(p) {
		available := len(r.block) - r.pos
		take := len(p) - n
		if take > available {
			take = available
		}
		copy(p[n:], r.block[r.pos:r.pos+take])
		r.pos += take
		n += take
		if r.pos == len(r.block) {
			r.pos = 0
		}
	}
	return n, nil
}

func sanitizeFilename(title, ext string) string {
	name := strings.TrimSpace(title)
	name = strings.ReplaceAll(name, `"`, "")
	name = strings.ReplaceAll(name, "\n", " ")
	if ext != "" && !strings.HasSuffix(strings.ToLower(name), strings.ToLower(ext)) {
		name += ext
	}
	return path.Base(name)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// sourceRecorder records every mock API call with its declared request source.
func sourceRecorder(store *Store, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		source := r.Header.Get(HeaderRequestSource)
		if source == "" {
			source = "unknown"
		}
		w.Header().Set("X-Mock-Source", source)
		next.ServeHTTP(recorder, r)
		store.Record(RequestRecord{
			Method:         r.Method,
			Path:           r.URL.Path,
			Source:         source,
			Referer:        r.Referer(),
			BrowserReferer: r.Header.Get(HeaderBrowserReferer),
			UserAgent:      r.UserAgent(),
			RemoteAddr:     r.RemoteAddr,
			Status:         recorder.status,
			LinkID:         extractLinkID(r.URL.Path),
		})
	})
}

func extractLinkID(requestPath string) string {
	segments := strings.Split(strings.Trim(requestPath, "/"), "/")
	if len(segments) >= 4 && segments[0] == "mockapi" && segments[1] == "links" {
		return segments[2]
	}
	return ""
}

func sleepLatency(r *http.Request, store *Store) error {
	delay := store.Latency()
	if delay <= 0 {
		return nil
	}
	select {
	case <-time.After(delay):
		return nil
	case <-r.Context().Done():
		return r.Context().Err()
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAppError(w http.ResponseWriter, appErr *intent.AppError) {
	status := appErr.Status
	if status <= 0 {
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, errorEnvelope{Error: errorPayload{
		Code:    appErr.Code,
		Message: appErr.Message,
		Reason:  appErr.Reason,
		Details: appErr.Details,
	}})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			writeAppError(w, intent.NewError(intent.CodeBadRequest, "请求体为空",
				"该接口需要 JSON 请求体", http.StatusBadRequest))
			return false
		}
		writeAppError(w, intent.NewError(intent.CodeBadRequest, "请求 JSON 无效",
			"请求体无法解析："+err.Error(), http.StatusBadRequest))
		return false
	}
	return true
}
