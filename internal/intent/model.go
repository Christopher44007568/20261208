package intent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// SourceHop is one node in the provenance chain of a download link. The
// chain is ordered from the entry page the user clicked on, through any
// redirect/aggregation hops, to the final file host.
type SourceHop struct {
	Label  string `json:"label"`
	URL    string `json:"url"`
	Domain string `json:"domain"`
	Kind   string `json:"kind"` // entry | redirect | cdn
}

// Snapshot is the verified description of a download link shown in the
// confirmation dialog. The four security-relevant attributes are the final
// domain, file type (MIME), estimated size and the full source chain.
type Snapshot struct {
	LinkID      string      `json:"linkId"`
	Title       string      `json:"title"`
	FinalURL    string      `json:"finalUrl"`
	Domain      string      `json:"domain"`
	MIME        string      `json:"mime"`
	FileType    string      `json:"fileType"`
	Ext         string      `json:"ext"`
	SizeBytes   int64       `json:"sizeBytes"`
	SourceChain []SourceHop `json:"sourceChain"`
	Revision    int64       `json:"revision"`
	FetchedAt   time.Time   `json:"fetchedAt"`
}

// BindingAttrs is the exact attribute tuple a session grant is bound to.
type BindingAttrs struct {
	Domain string      `json:"domain"`
	MIME   string      `json:"mime"`
	Size   int64       `json:"sizeBytes"`
	Chain  []ChainLink `json:"sourceChain"`
}

// ChainLink is the canonical, order-sensitive projection of a source hop.
type ChainLink struct {
	URL    string `json:"url"`
	Domain string `json:"domain"`
}

// Binding returns the canonical attribute tuple used for grant binding.
func (s Snapshot) Binding() BindingAttrs {
	chain := make([]ChainLink, 0, len(s.SourceChain))
	for _, hop := range s.SourceChain {
		chain = append(chain, ChainLink{URL: strings.TrimSpace(hop.URL), Domain: NormalizeDomain(hop.Domain)})
	}
	return BindingAttrs{
		Domain: NormalizeDomain(s.Domain),
		MIME:   strings.ToLower(strings.TrimSpace(s.MIME)),
		Size:   s.SizeBytes,
		Chain:  chain,
	}
}

// Fingerprint is a stable SHA-256 hash of the bound attributes. Any change
// to domain, type, size or source chain produces a different fingerprint and
// therefore invalidates a session grant bound to an older snapshot.
func (s Snapshot) Fingerprint() string {
	payload, _ := json.Marshal(s.Binding())
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// FingerprintShort returns the first 12 hex chars for display.
func FingerprintShort(fp string) string {
	if len(fp) > 12 {
		return fp[:12]
	}
	return fp
}

// NormalizeDomain lowercases a host and strips a leading "www." only when
// the remaining host is non-empty, so display and binding stay consistent.
func NormalizeDomain(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	raw = strings.TrimPrefix(raw, "https://")
	raw = strings.TrimPrefix(raw, "http://")
	if host, err := url.Parse("https://" + raw); err == nil && host.Host != "" {
		raw = host.Hostname()
	}
	return strings.TrimPrefix(raw, "www.")
}

// HumanSize renders a byte count with binary units.
func HumanSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return strconv.FormatInt(bytes, 10) + " B"
	}
	value := float64(bytes)
	units := []string{"KB", "MB", "GB", "TB"}
	index := -1
	for value >= unit && index < len(units)-1 {
		value /= unit
		index++
	}
	rounded := strconv.FormatFloat(value, 'f', 1, 64)
	return rounded + " " + units[index]
}
