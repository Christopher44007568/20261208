// Package group builds the page / resource / directive groupings used by the
// UI and by group-scoped replay.
package group

import (
	"net/url"
	"sort"
	"strings"

	"cspreplay/internal/model"
)

const (
	DimensionPage      = "page"
	DimensionResource  = "resource"
	DimensionDirective = "directive"
)

// Key returns the stable grouping key for an event under a dimension.
func Key(dimension string, e *model.Event) string {
	switch dimension {
	case DimensionPage:
		return originPathKey(e.PageURI, e.PageHost)
	case DimensionResource:
		return resourceKey(e.BlockedURI, e.ResourceHost)
	case DimensionDirective:
		return e.Directive
	default:
		return dimension
	}
}

// originPathKey identifies a page by scheme+host+path (query strings and
// fragments are treated as the same page).
func originPathKey(rawURI, fallbackHost string) string {
	u, err := url.Parse(rawURI)
	if err != nil || u.Host == "" {
		if rawURI != "" {
			return rawURI
		}
		return fallbackHost
	}
	path := u.Path
	if path == "" {
		path = "/"
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host) + path
}

// resourceKey identifies a reported resource by its origin for URL
// resources; special CSP blocked-uri tokens keep their own bucket.
func resourceKey(blockedURI, fallbackHost string) string {
	b := strings.TrimSpace(blockedURI)
	lower := strings.ToLower(b)
	switch {
	case lower == "inline":
		return "inline"
	case lower == "eval":
		return "eval"
	case strings.HasPrefix(lower, "data:"):
		return "data:"
	case strings.HasPrefix(lower, "blob:"):
		return "blob:"
	}
	u, err := url.Parse(b)
	if err != nil || u.Host == "" {
		if b != "" {
			return b
		}
		return fallbackHost
	}
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "http", "ws":
			port = "80"
		case "https", "wss":
			port = "443"
		}
	}
	if (strings.EqualFold(u.Scheme, "https") && port == "443") ||
		(strings.EqualFold(u.Scheme, "http") && port == "80") ||
		(strings.EqualFold(u.Scheme, "wss") && port == "443") ||
		(strings.EqualFold(u.Scheme, "ws") && port == "80") {
		port = ""
	}
	if port != "" {
		return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Hostname()) + ":" + port
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Hostname())
}

// Group is one bucket of events for a dimension.
type Group struct {
	Dimension  string   `json:"dimension"`
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	Subtitle   string   `json:"subtitle,omitempty"`
	Count      int      `json:"count"`
	EventIDs   []string `json:"eventIds"`
	Directives []string `json:"directives"`
	Pages      []string `json:"pages,omitempty"`
	Hosts      []string `json:"hosts,omitempty"`
}

// Build groups events by the given dimension, sorted by count desc then key.
func Build(dimension string, events []*model.Event) []*Group {
	buckets := map[string]*Group{}
	for _, e := range events {
		k := Key(dimension, e)
		g, ok := buckets[k]
		if !ok {
			g = &Group{Dimension: dimension, Key: k, EventIDs: []string{}, Directives: []string{}}
			g.Label, g.Subtitle = labelFor(dimension, e)
			buckets[k] = g
		}
		g.Count++
		g.EventIDs = append(g.EventIDs, e.ID)
		g.Directives = addUnique(g.Directives, e.Directive)
		if e.PageURI != "" {
			g.Pages = addUnique(g.Pages, e.PageURI)
		}
		if e.ResourceHost != "" {
			g.Hosts = addUnique(g.Hosts, e.ResourceHost)
		}
	}
	out := make([]*Group, 0, len(buckets))
	for _, g := range buckets {
		sort.Strings(g.EventIDs)
		sort.Strings(g.Directives)
		sort.Strings(g.Pages)
		sort.Strings(g.Hosts)
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func labelFor(dimension string, e *model.Event) (label, subtitle string) {
	switch dimension {
	case DimensionPage:
		if e.PageHost != "" {
			return e.PageHost, e.PageURI
		}
		return e.PageURI, ""
	case DimensionResource:
		if e.ResourceHost != "" && e.ResourceHost != "(inline)" && e.ResourceHost != "(eval)" &&
			e.ResourceHost != "(data-uri)" && e.ResourceHost != "(blob-uri)" {
			return e.ResourceHost, e.BlockedURI
		}
		return e.BlockedURI, ""
	case DimensionDirective:
		return e.Directive, "CSP 指令 " + e.Directive
	default:
		return Key(dimension, e), ""
	}
}

func addUnique(xs []string, v string) []string {
	if v == "" {
		return xs
	}
	for _, x := range xs {
		if strings.EqualFold(x, v) {
			return xs
		}
	}
	return append(xs, v)
}

// ValidDimension reports whether d is a supported grouping dimension.
func ValidDimension(d string) bool {
	return d == DimensionPage || d == DimensionResource || d == DimensionDirective
}
