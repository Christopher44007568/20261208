// Package rules defines per-region telephone number rules and a
// conservative fallback used for unknown regions.
package rules

// Rule describes how national-significant numbers of one region are
// formatted in international notation.
type Rule struct {
	// Region is the ISO 3166-1 alpha-2 code (upper case).
	Region string `json:"region"`
	// CountryCode is the dialling code without a leading "+".
	CountryCode string `json:"countryCode"`
	// TrunkPrefix is the domestic trunk prefix (e.g. "0") that users
	// may type and that must be stripped before applying the rule.
	TrunkPrefix string `json:"trunkPrefix,omitempty"`
	// Groups are the national-significant digit group sizes, ordered
	// from the left. A nil slice means "no grouping" (fallback mode).
	Groups []int `json:"groups"`
	// MaxDigits is the maximum number of national-significant digits.
	MaxDigits int `json:"maxDigits"`
	// Known is false for the conservative fallback rule.
	Known bool `json:"known"`
}

// knownRules is an intentionally small built-in table. The design mirrors
// the JS table in web/rules.js so the API and the offline engine agree.
var knownRules = map[string]Rule{
	"US": {Region: "US", CountryCode: "1", Groups: []int{3, 3, 4}, MaxDigits: 10, Known: true},
	"CN": {Region: "CN", CountryCode: "86", TrunkPrefix: "0", Groups: []int{3, 4, 4}, MaxDigits: 11, Known: true},
	"GB": {Region: "GB", CountryCode: "44", TrunkPrefix: "0", Groups: []int{4, 3, 3}, MaxDigits: 10, Known: true},
	"DE": {Region: "DE", CountryCode: "49", TrunkPrefix: "0", Groups: []int{3, 4, 4}, MaxDigits: 11, Known: true},
	"JP": {Region: "JP", CountryCode: "81", TrunkPrefix: "0", Groups: []int{2, 4, 4}, MaxDigits: 10, Known: true},
}

// fallbackMaxDigits follows the E.164 cap of 15 digits. It is used only
// for regions we have no curated rule for, so no prefix or grouping is
// invented on their behalf.
const fallbackMaxDigits = 15

// Lookup returns the curated rule for region. When region is empty or
// unknown it returns a conservative fallback rule and ok=false. The
// fallback never adds a country prefix, never inserts separators and only
// enforces the 15-digit E.164 safety bound.
func Lookup(region string) (rule Rule, ok bool) {
	if r, found := knownRules[region]; found {
		return r, true
	}
	return Rule{
		Region:    region,
		Groups:    nil,
		MaxDigits: fallbackMaxDigits,
		Known:     false,
	}, false
}

// Regions lists the curated region codes in stable display order.
func Regions() []string {
	return []string{"US", "CN", "GB", "DE", "JP"}
}
