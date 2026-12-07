package secureprint

import "strings"

// redactMarker replaces hidden values; it is intentionally static so no
// source data leaks into the print output.
const redactMarker = "[已隐藏]"

// defaultSensitiveKeys lists keys treated as sensitive on every page type.
var defaultSensitiveKeys = map[string]bool{
	"idNumber":    true,
	"bankAccount": true,
	"phone":       true,
	"email":       true,
	"salary":      true,
	"diagnosis":   true,
}

// pageSensitiveKeys adds page-type specific rules. A field is hidden when
// it is flagged sensitive, matches a global key, matches a page-type key,
// or is listed in the per-request RedactKeys.
var pageSensitiveKeys = map[PageType]map[string]bool{
	PageProfile: {
		"homeAddress": true,
		"dateOfBirth": true,
	},
	PageFinance: {
		"transactionDetail": true,
		"creditLimit":       true,
	},
	PageMedical: {
		"prescription": true,
		"labResult":    true,
	},
}

func (c PolicyConfig) mustHide(p Page, f Field) bool {
	if f.Sensitive || defaultSensitiveKeys[f.Key] {
		return true
	}
	if keys, ok := pageSensitiveKeys[p.Type]; ok && keys[f.Key] {
		return true
	}
	for _, key := range c.RedactKeys {
		if key == f.Key {
			return true
		}
	}
	return false
}

func (c PolicyConfig) typeAllowed(t PageType) bool {
	if len(c.AllowedTypes) == 0 {
		return true
	}
	for _, allowed := range c.AllowedTypes {
		if allowed == t {
			return true
		}
	}
	return false
}

// applyPolicy produces sanitized print pages. Removed fields are dropped;
// redacted fields stay visible with a fixed marker while preserving the
// original value on the retained snapshot for later restoration.
func applyPolicy(doc *Document, cfg PolicyConfig) []PrintPage {
	mode := cfg.Mode
	if mode == "" {
		mode = MaskRedact
	}
	out := make([]PrintPage, 0, len(doc.Pages))
	for _, page := range doc.Pages {
		if !cfg.typeAllowed(page.Type) {
			continue
		}
		pp := PrintPage{
			SourcePage: page.ID,
			Type:       page.Type,
			Title:      page.Title,
			Fields:     make([]PrintField, 0, len(page.Fields)),
		}
		for _, field := range page.Fields {
			if !cfg.mustHide(page, field) {
				pp.Fields = append(pp.Fields, PrintField{
					Key: field.Key, Label: field.Label, Value: field.Value,
				})
				continue
			}
			if mode == MaskRemove {
				continue
			}
			pp.Fields = append(pp.Fields, PrintField{
				Key:      field.Key,
				Label:    field.Label,
				Value:    redactMarker,
				Hidden:   true,
				Original: field.Value,
			})
		}
		out = append(out, pp)
	}
	return out
}

// hiddenKeys reports the keys hidden on a print page, for the manifest.
func (p PrintPage) hiddenKeys() []string {
	var keys []string
	for _, f := range p.Fields {
		if f.Hidden {
			keys = append(keys, f.Key)
		}
	}
	return keys
}

// containsScript is a cheap server-side heuristic; the client performs a
// structural sanitization as defence in depth before preview rendering.
func containsScript(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(lower, "<script") ||
		strings.Contains(lower, "onerror") ||
		strings.Contains(lower, "onload") ||
		strings.Contains(lower, "javascript:")
}
