package sim

import (
	"net/http"
	"time"
)

// Write processes one storage write attempt. The same IdempotencyKey retried
// after a timeout never applies the value twice: the first applied write is
// remembered and later attempts replay it.
func (s *Sim) Write(req WriteRequest) WriteResult {
	if req.IdempotencyKey == "" {
		req.IdempotencyKey = "auto-" + req.Key
	}

	s.mu.Lock()
	s.seq++
	seq := s.seq
	s.idemCount[req.IdempotencyKey]++
	attempt := s.idemCount[req.IdempotencyKey]
	s.keyHits[req.Key]++
	hit := s.keyHits[req.Key]
	fault := s.faultForLocked(req.Key)
	now := s.now()

	// Permanent rejections: nothing is stored and no terminal idempotency
	// record is created, so clearing the fault and retrying can succeed.
	if reject := s.rejectionLocked(fault); reject != nil {
		entry := RequestLogEntry{
			Seq: seq, IdempotencyKey: req.IdempotencyKey, Key: req.Key,
			Attempt: attempt, FaultMode: fault.Mode, DelayMS: fault.DelayMS,
			Outcome: rejectionOutcome(reject.Code), Applied: false, At: now,
		}
		s.requests = append(s.requests, entry)
		s.stats.RejectedWrites++
		s.mu.Unlock()
		return *reject
	}

	// Transient fast failure (flaky-503): the caller is expected to resend.
	if fault.Mode == ModeFlaky503 && hit <= fault.FailAttempts {
		entry := RequestLogEntry{
			Seq: seq, IdempotencyKey: req.IdempotencyKey, Key: req.Key,
			Attempt: attempt, FaultMode: fault.Mode, DelayMS: fault.DelayMS,
			Outcome: "transient-503", Applied: false, At: now,
		}
		s.requests = append(s.requests, entry)
		s.mu.Unlock()
		return WriteResult{
			OK: false, Attempt: attempt, Seq: seq, Code: CodeTransient,
			Message:    "模拟抖动：第 " + itoa(hit) + " 次请求返回 503，客户端应重发",
			HTTPStatus: http.StatusServiceUnavailable,
		}
	}

	// Apply once per idempotency key; resends replay the stored item.
	applied := false
	replay := false
	var item *Item
	if storedKey, dup := s.idem[req.IdempotencyKey]; dup {
		replay = true
		item = s.items[storedKey]
		s.stats.DedupedResends++
	} else {
		prev := s.items[req.Key]
		revision := 1
		if prev != nil {
			revision = prev.Revision + 1
		}
		item = &Item{
			Key: req.Key, Value: append([]byte(nil), req.Value...),
			IdempotencyKey: req.IdempotencyKey, Revision: revision, AppliedAt: now,
		}
		s.items[req.Key] = item
		s.idem[req.IdempotencyKey] = req.Key
		applied = true
		s.stats.AppliedWrites++
	}

	outcome := "applied"
	if replay {
		outcome = "deduped"
	}
	entry := RequestLogEntry{
		Seq: seq, IdempotencyKey: req.IdempotencyKey, Key: req.Key,
		Attempt: attempt, FaultMode: fault.Mode, DelayMS: fault.DelayMS,
		Outcome: outcome, Applied: applied, At: now,
	}
	s.requests = append(s.requests, entry)
	delay := delayFor(fault, hit)
	s.mu.Unlock()

	// Delay outside the lock so state polling stays responsive while the
	// slow response is in flight. The write itself is already durable in the
	// simulator, which is exactly the timeout-but-landed difference case.
	if delay > 0 {
		s.sleeper(delay)
	}

	itemCopy := *item
	if itemCopy.Value != nil {
		itemCopy.Value = append([]byte(nil), item.Value...)
	}
	return WriteResult{
		OK: true, Replay: replay, Attempt: attempt, Seq: seq, Item: &itemCopy,
		HTTPStatus: http.StatusOK,
	}
}

func (s *Sim) rejectionLocked(f Fault) *WriteResult {
	switch f.Mode {
	case ModeQuota:
		return &WriteResult{OK: false, Code: CodeQuota,
			Message:    "模拟容量不足：存储配额已用尽（QuotaExceededError），写入被拒绝",
			HTTPStatus: http.StatusInsufficientStorage}
	case ModePrivacy:
		return &WriteResult{OK: false, Code: CodePrivacy,
			Message:    "模拟隐私模式：存储被禁用，写入未执行且不会被记为成功",
			HTTPStatus: http.StatusServiceUnavailable}
	case ModeError:
		return &WriteResult{OK: false, Code: CodeInternal,
			Message:    "模拟存储服务内部错误（500）",
			HTTPStatus: http.StatusInternalServerError}
	default:
		return nil
	}
}

func rejectionOutcome(code string) string {
	switch code {
	case CodeQuota:
		return "rejected-quota"
	case CodePrivacy:
		return "rejected-privacy"
	case CodeInternal:
		return "rejected-error"
	default:
		return "rejected"
	}
}

func (s *Sim) faultForLocked(key string) Fault {
	if f, ok := s.keyFaults[key]; ok {
		return f
	}
	if s.global.Mode != "" {
		return s.global
	}
	return Fault{Scope: "global", Mode: ModeOK}
}

func delayFor(f Fault, hit int) time.Duration {
	switch f.Mode {
	case ModeTimeoutOnce:
		if hit == 1 {
			ms := f.DelayMS
			if ms <= 0 {
				ms = 1200
			}
			return time.Duration(ms) * time.Millisecond
		}
	case ModeTimeoutAlways:
		ms := f.DelayMS
		if ms <= 0 {
			ms = 1200
		}
		return time.Duration(ms) * time.Millisecond
	case ModeOK:
		if f.DelayMS > 0 {
			return time.Duration(f.DelayMS) * time.Millisecond
		}
	}
	return 0
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
