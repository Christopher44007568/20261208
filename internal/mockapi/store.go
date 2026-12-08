package mockapi

import (
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"sync"
	"time"

	"download-intent-confirmer/internal/intent"
)

func mustParse(raw string) *url.URL {
	parsed, err := url.Parse(raw)
	if err != nil {
		return &url.URL{}
	}
	return parsed
}

// RequestRecord is one observed call to the mock API. The Source field is the
// caller-declared request origin (X-Request-Source); Referer is the HTTP
// Referer header; BrowserReferer carries the original page referer forwarded
// by the confirmer backend.
type RequestRecord struct {
	ID             string    `json:"id"`
	At             time.Time `json:"at"`
	Method         string    `json:"method"`
	Path           string    `json:"path"`
	Source         string    `json:"source"`
	Referer        string    `json:"referer"`
	BrowserReferer string    `json:"browserReferer,omitempty"`
	UserAgent      string    `json:"userAgent"`
	RemoteAddr     string    `json:"remoteAddr"`
	Status         int       `json:"status"`
	LinkID         string    `json:"linkId,omitempty"`
	Note           string    `json:"note,omitempty"`
}

// TempToken is a short-lived temporary download address minted for an open
// confirmation. Cancel releases it; released tokens can never serve bytes.
type TempToken struct {
	ID            string          `json:"id"`
	Token         string          `json:"token"`
	URL           string          `json:"url"`
	LinkID        string          `json:"linkId"`
	Revision      int64           `json:"revision"`
	Snapshot      intent.Snapshot `json:"snapshot"`
	CreatedAt     time.Time       `json:"createdAt"`
	ExpiresAt     time.Time       `json:"expiresAt"`
	Released      bool            `json:"released"`
	ReleasedAt    *time.Time      `json:"releasedAt,omitempty"`
	ReleaseReason string          `json:"releaseReason,omitempty"`
}

// Scenario controls deterministic failure and source-change drills.
type Scenario struct {
	Mode         string    `json:"mode"`
	TargetLinkID string    `json:"targetLinkId,omitempty"`
	LatencyMS    int       `json:"latencyMs"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Store is the in-memory state of the Go mock API. Concurrency safe.
type Store struct {
	mu       sync.RWMutex
	links    map[string]LinkFixture
	order    []string
	tokens   map[string]*TempToken
	tokenIdx map[string]string // random token -> token id
	requests []RequestRecord
	scenario Scenario
	reqSeq   int64
	tokSeq   int64
	now      func() time.Time
	ttl      time.Duration
}

func NewStore() *Store {
	store := &Store{
		links:    make(map[string]LinkFixture),
		tokens:   make(map[string]*TempToken),
		tokenIdx: make(map[string]string),
		scenario: Scenario{Mode: ScenarioOK, UpdatedAt: time.Now()},
		now:      time.Now,
		ttl:      10 * time.Minute,
	}
	for _, fixture := range DefaultCatalog() {
		store.links[fixture.ID] = fixture
		store.order = append(store.order, fixture.ID)
	}
	return store
}

// Links returns catalog summaries in fixed order.
func (s *Store) Links() []LinkFixture {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]LinkFixture, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.links[id])
	}
	return out
}

// Link returns a fixture.
func (s *Store) Link(id string) (LinkFixture, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	link, ok := s.links[id]
	return link, ok
}

// EffectiveSnapshot returns the snapshot currently served for a link,
// applying the source-changed scenario when targeted at this link.
func (s *Store) EffectiveSnapshot(linkID string) (intent.Snapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	link, ok := s.links[linkID]
	if !ok {
		return intent.Snapshot{}, false
	}
	return s.snapshotForLocked(link), true
}

// snapshotForLocked resolves the effective snapshot under the store lock.
func (s *Store) snapshotForLocked(link LinkFixture) intent.Snapshot {
	changed := s.scenario.Mode == ScenarioSourceChanged &&
		(s.scenario.TargetLinkID == "" || s.scenario.TargetLinkID == link.ID)
	if changed {
		if link.Changed != nil {
			snap := *link.Changed
			snap.FetchedAt = s.now()
			return snap
		}
		snap := synthesizedChange(link.Base)
		snap.FetchedAt = s.now()
		return snap
	}
	snap := link.Base
	snap.FetchedAt = s.now()
	return snap
}

// synthesizedChange builds a source-provenance variant for catalog links
// without an explicit Changed fixture: the entry (and redirect) hops move to
// mirror hosts while the final file attributes stay the same.
func synthesizedChange(base intent.Snapshot) intent.Snapshot {
	snap := base
	snap.Revision = base.Revision + 1
	snap.SourceChain = append([]intent.SourceHop(nil), base.SourceChain...)
	if len(snap.SourceChain) > 0 {
		snap.SourceChain[0] = intent.SourceHop{
			Label:  "外部镜像站 · 资源页",
			Kind:   "entry",
			URL:    "https://mirror.resources-example.org/p/" + base.LinkID,
			Domain: "mirror.resources-example.org",
		}
	}
	for i := 1; i < len(snap.SourceChain)-1; i++ {
		if snap.SourceChain[i].Kind == "redirect" {
			snap.SourceChain[i] = intent.SourceHop{
				Label:  "镜像跳转服务",
				Kind:   "redirect",
				URL:    "https://relay.source-mirror.example.io/go/" + base.LinkID,
				Domain: "relay.source-mirror.example.io",
			}
		}
	}
	return snap
}

// SetScenario updates the drill scenario.
func (s *Store) SetScenario(scenario Scenario) Scenario {
	s.mu.Lock()
	defer s.mu.Unlock()
	scenario.UpdatedAt = s.now()
	s.scenario = scenario
	return scenario
}

// ResetScenario restores normal operation.
func (s *Store) ResetScenario() Scenario {
	return s.SetScenario(Scenario{Mode: ScenarioOK, UpdatedAt: s.now()})
}

// GetScenario returns the current scenario.
func (s *Store) GetScenario() Scenario {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scenario
}

// Latency returns the configured artificial delay.
func (s *Store) Latency() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.scenario.LatencyMS <= 0 {
		return 0
	}
	return time.Duration(s.scenario.LatencyMS) * time.Millisecond
}

// Record appends a source request record and returns its copy.
func (s *Store) Record(record RequestRecord) RequestRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqSeq++
	record.ID = "req-" + formatSeq(s.reqSeq)
	if record.At.IsZero() {
		record.At = s.now()
	}
	s.requests = append(s.requests, record)
	return record
}

// Requests returns the recorded source requests, newest last (callers may
// reverse for display).
func (s *Store) Requests() []RequestRecord {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]RequestRecord(nil), s.requests...)
	return out
}

// MintToken creates a temporary download address bound to the snapshot
// revision the caller prepared against. A stale revision is rejected so a
// source change between prepare and confirm cannot reuse the old address.
func (s *Store) MintToken(linkID string, revision int64) (*TempToken, *intent.AppError) {
	s.mu.Lock()
	defer s.mu.Unlock()
	link, ok := s.links[linkID]
	if !ok {
		return nil, intent.NewError(intent.CodeNotFound, "链接不存在",
			"mock API 目录中没有该链接 ID："+linkID, 404)
	}
	current := s.snapshotForLocked(link)
	if revision != 0 && revision != current.Revision {
		return nil, intent.NewError(
			intent.CodeVersionConflict,
			"临时地址绑定的来源版本已过期",
			"请求基于 v"+formatSeq(revision)+"，当前来源版本为 v"+formatSeq(current.Revision)+
				"；旧临时地址不能继续使用，请重新获取意图",
			409,
		).WithDetails(map[string]any{
			"yourRevision":    revision,
			"currentRevision": current.Revision,
		})
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return nil, intent.NewError(intent.CodeUpstreamFailure, "生成临时令牌失败", err.Error(), 500)
	}
	tokenValue := hex.EncodeToString(raw)
	s.tokSeq++
	now := s.now()
	token := &TempToken{
		ID:        "tok-" + formatSeq(s.tokSeq),
		Token:     tokenValue,
		URL:       "/mockapi/t/" + tokenValue,
		LinkID:    linkID,
		Revision:  current.Revision,
		Snapshot:  current,
		CreatedAt: now,
		ExpiresAt: now.Add(s.ttl),
	}
	s.tokens[token.ID] = token
	s.tokenIdx[tokenValue] = token.ID
	return token, nil
}

// TokenByValue resolves a token from its URL path.
func (s *Store) TokenByValue(value string) (*TempToken, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.tokenIdx[value]
	if !ok {
		return nil, false
	}
	token := s.tokens[id]
	clone := *token
	return &clone, true
}

// TokenByID returns a token copy.
func (s *Store) TokenByID(id string) (*TempToken, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	token, ok := s.tokens[id]
	if !ok {
		return nil, false
	}
	clone := *token
	return &clone, true
}

// Release revokes a temporary address. It is idempotent.
func (s *Store) Release(id, reason string) (*TempToken, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, ok := s.tokens[id]
	if !ok {
		return nil, false
	}
	if !token.Released {
		now := s.now()
		token.Released = true
		token.ReleasedAt = &now
		token.ReleaseReason = reason
	}
	clone := *token
	return &clone, true
}

func formatSeq(v int64) string {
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
