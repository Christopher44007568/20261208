package csp

import (
	"net/url"
	"strings"
)

// matchSourceListForPage evaluates 'self', scheme sources and host sources
// against the document origin. It performs no network access.
func matchSourceListForPage(tokens []string, pageURI, resource string) (bool, string) {
	ru, err := url.Parse(resource)
	if err != nil {
		return false, ""
	}
	page, _ := url.Parse(pageURI)
	for _, raw := range tokens {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		ct := CanonicalToken(tok)
		if ct == "'self'" {
			if page != nil && originEqual(page, ru) {
				return true, tok
			}
			continue
		}
		if strings.HasPrefix(tok, "'") {
			continue
		}
		if sourceMatches(tok, ru) {
			return true, tok
		}
	}
	return false, ""
}

func originEqual(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) &&
		strings.EqualFold(a.Hostname(), b.Hostname()) &&
		effectivePort(a) == effectivePort(b)
}

func sourceMatches(expr string, ru *url.URL) bool {
	expr = strings.TrimSpace(expr)
	lower := strings.ToLower(expr)

	// Scheme source: "https:" / "data:" / "blob:".
	if strings.HasSuffix(lower, ":") && !strings.Contains(lower, "//") {
		return strings.EqualFold(strings.TrimSuffix(expr, ":"), ru.Scheme)
	}

	scheme := ""
	hostPart := expr
	if strings.Contains(lower, "://") {
		parts := strings.SplitN(expr, "://", 2)
		scheme = strings.ToLower(parts[0])
		hostPart = parts[1]
	}
	if scheme != "" && !strings.EqualFold(scheme, ru.Scheme) {
		return false
	}

	pathPart := ""
	if i := strings.Index(hostPart, "/"); i >= 0 {
		pathPart = hostPart[i:]
		hostPart = hostPart[:i]
	}
	host := hostPart
	port := ""
	if h, p, ok := splitHostPort(host); ok {
		host, port = h, p
	}

	hostOK := false
	switch {
	case strings.HasPrefix(host, "*."):
		suffix := strings.ToLower(host[1:]) // ".example.com"
		rh := strings.ToLower(ru.Hostname())
		hostOK = strings.HasSuffix(rh, suffix) && rh != strings.TrimPrefix(suffix, ".")
	case host == "*":
		hostOK = ru.Hostname() != "" && (ru.Scheme == "http" || ru.Scheme == "https" ||
			ru.Scheme == "ws" || ru.Scheme == "wss")
	default:
		hostOK = strings.EqualFold(host, ru.Hostname())
	}
	if !hostOK {
		return false
	}

	if port != "" && port != "*" && port != effectivePort(ru) {
		return false
	}

	if pathPart != "" && pathPart != "/" {
		rp := ru.Path
		if rp == "" {
			rp = "/"
		}
		if !pathPrefixMatch(pathPart, rp) {
			return false
		}
	}
	return true
}

func splitHostPort(h string) (string, string, bool) {
	if strings.HasPrefix(h, "[") {
		end := strings.Index(h, "]")
		if end < 0 {
			return h, "", false
		}
		host := h[1:end]
		rest := h[end+1:]
		if strings.HasPrefix(rest, ":") && isAllDigits(rest[1:]) {
			return host, rest[1:], true
		}
		return host, "", true
	}
	if i := strings.LastIndex(h, ":"); i >= 0 && isAllDigits(h[i+1:]) {
		return h[:i], h[i+1:], true
	}
	return h, "", false
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "ws":
		return "80"
	case "https", "wss":
		return "443"
	}
	return ""
}

// pathPrefixMatch implements CSP path prefix matching with segment awareness.
func pathPrefixMatch(exprPath, resPath string) bool {
	if strings.HasSuffix(exprPath, "/") {
		return strings.HasPrefix(resPath, exprPath)
	}
	if resPath == exprPath {
		return true
	}
	return strings.HasPrefix(resPath, exprPath+"/")
}

func resolveURI(pageURI, blocked string) string {
	blocked = strings.TrimSpace(blocked)
	if pageURI == "" {
		return blocked
	}
	pu, err := url.Parse(pageURI)
	if err != nil {
		return blocked
	}
	bu, err := url.Parse(blocked)
	if err != nil {
		return blocked
	}
	return pu.ResolveReference(bu).String()
}

func hasToken(tokens []string, prefix string) bool {
	for _, t := range tokens {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(t)), prefix) {
			return true
		}
	}
	return false
}

func containsToken(tokens []string, exact string) bool {
	for _, t := range tokens {
		if CanonicalToken(t) == exact {
			return true
		}
	}
	return false
}
