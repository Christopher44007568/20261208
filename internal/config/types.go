package config

// ScriptKey identifies an independent typography system.
type ScriptKey string

const (
	Latin     ScriptKey = "latin"
	Arabic    ScriptKey = "arabic"
	EastAsian ScriptKey = "east_asian"
)

// AllScripts returns every supported script in the stable UI order.
func AllScripts() []ScriptKey {
	return []ScriptKey{Latin, Arabic, EastAsian}
}

// Valid reports whether the key names a supported script.
func (k ScriptKey) Valid() bool {
	for _, s := range AllScripts() {
		if s == k {
			return true
		}
	}
	return false
}

// TypographyConfig holds the independent typographic scale of one script.
type TypographyConfig struct {
	// FontSizePx is the paragraph base font size in CSS pixels.
	FontSizePx float64 `json:"fontSizePx"`
	// LineHeight is a unitless CSS line-height multiplier.
	LineHeight float64 `json:"lineHeight"`
	// ReadableWidthCh is the measure cap expressed in per-script ch units.
	ReadableWidthCh float64 `json:"readableWidthCh"`
}

// ScriptsConfig maps each script to its independent typography config.
type ScriptsConfig map[ScriptKey]TypographyConfig
