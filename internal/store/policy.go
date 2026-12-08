package store

import (
	"fmt"
	"time"

	"cspreplay/internal/csp"
	"cspreplay/internal/model"
)

// PolicyUpdateResult is returned by AddPolicyVersion.
type PolicyUpdateResult struct {
	Version     *PolicyVersion        `json:"version"`
	Previous    *PolicyVersion        `json:"previous"`
	Changes     []csp.DirectiveChange `json:"changes"`
	ChangeNames []string              `json:"changedDirectives"`
}

// AddPolicyVersion validates edited policy text and appends a new immutable
// version. Identical content returns ErrPolicyUnchanged without creating a
// version. The current pointer moves to the new version; history is retained.
func (s *Store) AddPolicyVersion(text, note string) (*PolicyUpdateResult, error) {
	parsed, err := csp.Parse(text)
	if err != nil {
		return nil, err
	}
	canonical := parsed.Raw
	hash := model.PolicyHash(canonical)

	s.mu.Lock()
	defer s.mu.Unlock()

	current := s.currentLocked()
	if current != nil && current.Hash == hash {
		return nil, ErrPolicyUnchanged
	}

	var changes []csp.DirectiveChange
	var previousParsed *csp.Policy
	if current != nil {
		previousParsed, err = csp.Parse(current.Text)
		if err != nil {
			return nil, fmt.Errorf("当前策略版本无法解析: %w", err)
		}
		changes = csp.Diff(previousParsed, parsed)
	}

	s.data.PolicySeq++
	pv := &PolicyVersion{
		ID:        fmt.Sprintf("policy-v%d", s.data.PolicySeq),
		Revision:  s.data.PolicySeq,
		Text:      canonical,
		Hash:      hash,
		Note:      note,
		Source:    "user",
		CreatedAt: time.Now().UTC().Format(timestampLayout),
	}
	s.data.Policies = append(s.data.Policies, pv)
	s.data.CurrentPolicyID = pv.ID
	if err := s.persistLocked(); err != nil {
		return nil, fmt.Errorf("策略版本已生成但持久化失败: %w", err)
	}
	return &PolicyUpdateResult{
		Version:     pv,
		Previous:    current,
		Changes:     changes,
		ChangeNames: csp.ChangedDirectiveNames(changes),
	}, nil
}

// PolicyText returns the text of a version (or the current one).
func (s *Store) PolicyText(id string) (string, *csp.Policy, error) {
	pv, ok := s.PolicyVersion(id)
	if !ok {
		cur := s.CurrentPolicy()
		pv = cur
	}
	p, err := csp.Parse(pv.Text)
	if err != nil {
		return pv.Text, nil, err
	}
	return pv.Text, p, nil
}

func (s *Store) currentLocked() *PolicyVersion {
	for _, p := range s.data.Policies {
		if p.ID == s.data.CurrentPolicyID {
			return p
		}
	}
	if len(s.data.Policies) > 0 {
		return s.data.Policies[len(s.data.Policies)-1]
	}
	return nil
}
