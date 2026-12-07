package config

// DefaultConfig returns the built-in typographic scales.
//
// Each script gets an independent scale: Latin uses a compact measure,
// Arabic needs a larger line height for tall letterforms, and CJK text
// uses a larger font size with a looser measure.
func DefaultConfig() ScriptsConfig {
	return ScriptsConfig{
		Latin: TypographyConfig{
			FontSizePx:      16,
			LineHeight:      1.5,
			ReadableWidthCh: 65,
		},
		Arabic: TypographyConfig{
			FontSizePx:      17,
			LineHeight:      1.7,
			ReadableWidthCh: 55,
		},
		EastAsian: TypographyConfig{
			FontSizePx:      18,
			LineHeight:      1.8,
			ReadableWidthCh: 40,
		},
	}
}

// Clone returns a deep copy so callers can mutate it without sharing maps.
func (c ScriptsConfig) Clone() ScriptsConfig {
	out := make(ScriptsConfig, len(c))
	for k, v := range c {
		out[k] = v
	}
	return out
}
