package proxy

import (
	"fmt"
	"strings"

	"facetexplorer/internal/facet"
)

// Condition token wire format for GET /api/explore:
//
//	c=<facetKey>.<value>.<mode>
//
// Keys and values are stable slugs ([a-z0-9_]) and mode is include|exclude,
// so the dot separator is unambiguous. Repeated c parameters combine.
func encodeCondition(c facet.Condition) string {
	return c.FacetKey + "." + c.Value + "." + string(c.Mode)
}

func parseConditionToken(token string) (facet.Condition, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return facet.Condition{}, fmt.Errorf("%w: %q（期望格式 facetKey.value.include|exclude）",
			facet.ErrMalformedCondition, token)
	}
	mode := facet.Mode(parts[2])
	if !facet.ValidMode(mode) {
		return facet.Condition{}, fmt.Errorf("%w: mode %q", facet.ErrInvalidMode, parts[2])
	}
	return facet.Condition{FacetKey: parts[0], Value: parts[1], Mode: mode}, nil
}

// parseConditionTokens decodes repeated query tokens, collecting malformed
// input as a renderable condition error.
func parseConditionTokens(tokens []string) ([]facet.Condition, error) {
	conds := make([]facet.Condition, 0, len(tokens))
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		c, err := parseConditionToken(token)
		if err != nil {
			return nil, err
		}
		conds = append(conds, c)
	}
	return conds, nil
}
