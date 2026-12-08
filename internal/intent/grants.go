package intent

import (
	"sort"
	"strconv"
	"sync"
	"time"
)

// GrantStatus tracks the lifecycle of a session authorization.
type GrantStatus string

const (
	GrantActive      GrantStatus = "active"
	GrantInvalidated GrantStatus = "invalidated"
)

// Grant is a user's "remember this choice for the session" decision. It is
// bound to the exact attribute fingerprint of the snapshot it was issued
// for; a source change that alters domain/type/size/chain cannot reuse it.
type Grant struct {
	ID            string      `json:"id"`
	SessionID     string      `json:"sessionId"`
	LinkID        string      `json:"linkId"`
	Fingerprint   string      `json:"fingerprint"`
	Attrs         Snapshot    `json:"attrs"`
	Decision      string      `json:"decision"` // allow
	Status        GrantStatus `json:"status"`
	GrantedAt     time.Time   `json:"grantedAt"`
	InvalidatedAt *time.Time  `json:"invalidatedAt,omitempty"`
	InvalidReason string      `json:"invalidReason,omitempty"`
}

// GrantStore is an in-memory, session-scoped grant registry. All methods are
// safe for concurrent use. The store lives for the process lifetime and is
// therefore exactly "one session" scope when paired with a session id that
// the browser drops at exit.
type GrantStore struct {
	mu     sync.RWMutex
	grants map[string]*Grant // key: sessionID + "\x00" + fingerprint
	seq    int64
	now    func() time.Time
}

func NewGrantStore() *GrantStore {
	return &GrantStore{grants: make(map[string]*Grant), now: time.Now}
}

func grantKey(sessionID, fingerprint string) string {
	return sessionID + "\x00" + fingerprint
}

// Remember records (or refreshes) an active allow grant for the exact
// snapshot attributes. A previous grant for the same session+link bound to
// a different fingerprint is marked invalid due to source change.
func (g *GrantStore) Remember(sessionID string, snap Snapshot) *Grant {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	fp := snap.Fingerprint()

	for _, existing := range g.grants {
		if existing.SessionID == sessionID && existing.LinkID == snap.LinkID &&
			existing.Fingerprint != fp && existing.Status == GrantActive {
			g.invalidateLocked(existing, "source_changed",
				"来源信息（域名/类型/大小/来源链）已变化，旧会话授权失效")
		}
	}

	key := grantKey(sessionID, fp)
	if existing, ok := g.grants[key]; ok {
		existing.Status = GrantActive
		existing.Attrs = snap
		existing.GrantedAt = now
		existing.InvalidatedAt = nil
		existing.InvalidReason = ""
		return existing
	}
	g.seq++
	grant := &Grant{
		ID:          grantID(g.seq),
		SessionID:   sessionID,
		LinkID:      snap.LinkID,
		Fingerprint: fp,
		Attrs:       snap,
		Decision:    "allow",
		Status:      GrantActive,
		GrantedAt:   now,
	}
	g.grants[key] = grant
	return grant
}

// ActiveFor returns the active grant matching the session and snapshot
// fingerprint, or nil when no usable session authorization exists.
func (g *GrantStore) ActiveFor(sessionID string, snap Snapshot) *Grant {
	g.mu.RLock()
	defer g.mu.RUnlock()
	grant, ok := g.grants[grantKey(sessionID, snap.Fingerprint())]
	if !ok || grant.Status != GrantActive {
		return nil
	}
	copy := *grant
	return &copy
}

// InvalidateLinkGrants marks every active grant of a session for a link that
// is not bound to keepFP as invalid. It is invoked when refreshed source
// information differs from what was authorized.
func (g *GrantStore) InvalidateLinkGrants(sessionID, linkID, keepFP, reason string) []*Grant {
	g.mu.Lock()
	defer g.mu.Unlock()
	var changed []*Grant
	for _, grant := range g.grants {
		if grant.SessionID != sessionID || grant.LinkID != linkID {
			continue
		}
		if grant.Fingerprint == keepFP || grant.Status != GrantActive {
			continue
		}
		g.invalidateLocked(grant, "source_changed", reason)
		copy := *grant
		changed = append(changed, &copy)
	}
	sort.Slice(changed, func(i, j int) bool { return changed[i].ID < changed[j].ID })
	return changed
}

// ListSession returns all grants for a session, newest first.
func (g *GrantStore) ListSession(sessionID string) []*Grant {
	g.mu.RLock()
	defer g.mu.RUnlock()
	var out []*Grant
	for _, grant := range g.grants {
		if grant.SessionID == sessionID {
			copy := *grant
			out = append(out, &copy)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].GrantedAt.After(out[j].GrantedAt) })
	return out
}

func (g *GrantStore) invalidateLocked(grant *Grant, code, reason string) {
	now := g.now()
	grant.Status = GrantInvalidated
	grant.InvalidatedAt = &now
	grant.InvalidReason = reason
}

func grantID(seq int64) string {
	return "grt-" + strconv.FormatInt(seq, 10)
}
