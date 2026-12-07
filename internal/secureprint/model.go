// Package secureprint implements the document secure print orchestrator:
// page-type based sensitive-field hiding, deterministic pagination, print
// manifest generation and safe print-preview rendering.
package secureprint

import "time"

// PageType classifies a document page so field policies can be selected.
type PageType string

const (
	PageCover   PageType = "cover"
	PageProfile PageType = "profile"
	PageFinance PageType = "finance"
	PageMedical PageType = "medical"
	PageGeneric PageType = "generic"
)

// Field is a single content element on a page.
type Field struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Value may contain embedded markup, including hostile scripts.
	Value string `json:"value"`
	// Sensitive marks data that must never leave the client unmasked.
	Sensitive bool `json:"sensitive"`
}

// Page is one logical document page before pagination.
type Page struct {
	ID       string   `json:"id"`
	Type     PageType `json:"type"`
	Title    string   `json:"title"`
	Fields   []Field  `json:"fields"`
	Revision int64    `json:"revision"`
}

// Document is the full, unfiltered source document.
type Document struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Revision int64  `json:"revision"`
	Pages    []Page `json:"pages"`
}

// MaskMode controls how hidden fields are rendered.
type MaskMode string

const (
	MaskRedact MaskMode = "redact" // replace value with a fixed marker
	MaskRemove MaskMode = "remove" // drop the field entirely
)

// PolicyConfig selects field hiding behaviour for one orchestration.
type PolicyConfig struct {
	// AllowedTypes limits which page types are included; empty means all.
	AllowedTypes []PageType `json:"allowedTypes"`
	// RedactKeys forces masking even when a field is not flagged sensitive.
	RedactKeys []string `json:"redactKeys"`
	Mode       MaskMode `json:"mode"`
	// PageSize drives deterministic pagination; 0 means one page per source page.
	PageSize int `json:"pageSize"`
}

// PrintField is a field as it appears on a print page.
type PrintField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Value    string `json:"value"`
	Hidden   bool   `json:"hidden"`
	Original string `json:"original,omitempty"`
}

// PrintPage is one physical page in the paginated, sanitized print layout.
type PrintPage struct {
	Number     int          `json:"number"`
	SourcePage string       `json:"sourcePage"`
	Type       PageType     `json:"type"`
	Title      string       `json:"title"`
	Fields     []PrintField `json:"fields"`
}

// ManifestEntry describes a visible (non-removed) page in the print run.
type ManifestEntry struct {
	PageNumber int      `json:"pageNumber"`
	SourcePage string   `json:"sourcePage"`
	Title      string   `json:"title"`
	HiddenKeys []string `json:"hiddenKeys"`
	FieldCount int      `json:"fieldCount"`
}

// Manifest is the printable checklist. It shares the Version with the
// pagination so the two can never describe different content.
type Manifest struct {
	DocumentID  string          `json:"documentId"`
	Version     string          `json:"version"`
	Revision    int64           `json:"revision"`
	GeneratedAt time.Time       `json:"generatedAt"`
	TotalPages  int             `json:"totalPages"`
	TotalHidden int             `json:"totalHidden"`
	Entries     []ManifestEntry `json:"entries"`
}

// Snapshot is an immutable, versioned orchestration result. The original
// document is retained so a user can restore the complete data after
// filtering without another server round-trip.
type Snapshot struct {
	Version   string       `json:"version"`
	Document  *Document    `json:"document"`
	Policy    PolicyConfig `json:"policy"`
	Pages     []PrintPage  `json:"pages"`
	Manifest  *Manifest    `json:"manifest"`
	CreatedAt time.Time    `json:"createdAt"`
}
