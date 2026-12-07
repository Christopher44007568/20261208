package secureprint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// Status values returned by the orchestrator and the HTTP API.
const (
	StatusOK       = "OK"
	StatusEmpty    = "EMPTY"
	StatusConflict = "CONFLICT"
	StatusInvalid  = "INVALID"
)

// ConflictError reports that the document changed after the snapshot was
// built, so printing stale content is refused until the user re-filters.
type ConflictError struct {
	ExpectedRevision int64
	ActualRevision   int64
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("document revision changed: expected %d, got %d",
		e.ExpectedRevision, e.ActualRevision)
}

// paginate splits sanitized print pages into physical pages of PageSize
// fields while keeping each source page's fields together. PageSize 0
// keeps one source page per print page.
func paginate(pages []PrintPage, pageSize int) []PrintPage {
	if pageSize <= 0 {
		numbered := make([]PrintPage, len(pages))
		for i := range pages {
			pages[i].Number = i + 1
			numbered[i] = pages[i]
		}
		return numbered
	}
	var out []PrintPage
	number := 0
	for _, page := range pages {
		fields := page.Fields
		if len(fields) == 0 {
			number++
			page.Number = number
			page.Fields = nil
			out = append(out, page)
			continue
		}
		for start := 0; start < len(fields); start += pageSize {
			end := start + pageSize
			if end > len(fields) {
				end = len(fields)
			}
			number++
			chunk := page
			chunk.Number = number
			chunk.Fields = fields[start:end]
			out = append(out, chunk)
		}
	}
	return out
}

// contentVersion hashes the exact sanitized page set and policy so the
// pagination and the manifest always reference identical content.
func contentVersion(doc *Document, cfg PolicyConfig, pages []PrintPage) string {
	payload, _ := json.Marshal(struct {
		DocID  string       `json:"docId"`
		Policy PolicyConfig `json:"policy"`
		Pages  []PrintPage  `json:"pages"`
	}{DocID: doc.ID, Policy: cfg, Pages: pages})
	sum := sha256.Sum256(payload)
	return "v" + hex.EncodeToString(sum[:10])
}

func buildManifest(doc *Document, version string, pages []PrintPage) *Manifest {
	entries := make([]ManifestEntry, 0, len(pages))
	totalHidden := 0
	for _, page := range pages {
		hidden := page.hiddenKeys()
		totalHidden += len(hidden)
		entries = append(entries, ManifestEntry{
			PageNumber: page.Number,
			SourcePage: page.SourcePage,
			Title:      page.Title,
			HiddenKeys: hidden,
			FieldCount: len(page.Fields),
		})
	}
	return &Manifest{
		DocumentID:  doc.ID,
		Version:     version,
		Revision:    doc.Revision,
		GeneratedAt: time.Now().UTC(),
		TotalPages:  len(pages),
		TotalHidden: totalHidden,
		Entries:     entries,
	}
}

// Orchestrate builds an immutable snapshot: it applies the field policy,
// sanitizes every value, paginates deterministically and emits a manifest
// bound to the same content version.
func Orchestrate(doc *Document, cfg PolicyConfig) (*Snapshot, string) {
	if doc == nil || len(doc.Pages) == 0 {
		return nil, StatusEmpty
	}
	raw := applyPolicy(doc, cfg)
	sanitized := make([]PrintPage, 0, len(raw))
	for _, page := range raw {
		sanitized = append(sanitized, SanitizePage(page))
	}
	pages := paginate(sanitized, cfg.PageSize)
	if len(pages) == 0 {
		return nil, StatusEmpty
	}
	version := contentVersion(doc, cfg, pages)
	return &Snapshot{
		Version:   version,
		Document:  doc,
		Policy:    cfg,
		Pages:     pages,
		Manifest:  buildManifest(doc, version, pages),
		CreatedAt: time.Now().UTC(),
	}, StatusOK
}

// Verify checks that the underlying document still matches the snapshot
// revision before printing, rejecting concurrent modifications.
func (s *Snapshot) Verify(current *Document) error {
	if current == nil {
		return &ConflictError{ExpectedRevision: s.Document.Revision, ActualRevision: 0}
	}
	if current.Revision != s.Document.Revision {
		return &ConflictError{
			ExpectedRevision: s.Document.Revision,
			ActualRevision:   current.Revision,
		}
	}
	return nil
}

// PublicView returns sanitized pages without any Original values, safe to
// send to the browser. The full document stays server-side and inside the
// retained snapshot for explicit restoration.
func (s *Snapshot) PublicView() []PrintPage {
	out := make([]PrintPage, len(s.Pages))
	for i, page := range s.Pages {
		out[i] = SanitizePage(page)
	}
	return out
}
