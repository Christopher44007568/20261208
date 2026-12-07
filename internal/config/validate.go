package config

import (
	"fmt"
	"math"
)

// Bounds applied uniformly so stored configs always produce sane CSS.
const (
	MinFontSizePx = 8
	MaxFontSizePx = 48
	MinLineHeight = 1.0
	MaxLineHeight = 3.0
	MinWidthCh    = 10
	MaxWidthCh    = 120
)

// ValidateOne validates a single script config and returns a field path
// such as "arabic.lineHeight" in the error when a value is out of range.
func ValidateOne(script ScriptKey, c TypographyConfig) error {
	if !script.Valid() {
		return fmt.Errorf("unknown script %q", script)
	}
	if err := checkNumber(script, "fontSizePx", c.FontSizePx, MinFontSizePx, MaxFontSizePx); err != nil {
		return err
	}
	if err := checkNumber(script, "lineHeight", c.LineHeight, MinLineHeight, MaxLineHeight); err != nil {
		return err
	}
	return checkNumber(script, "readableWidthCh", c.ReadableWidthCh, MinWidthCh, MaxWidthCh)
}

// ValidateAll checks every script; unknown or missing scripts are rejected.
func ValidateAll(c ScriptsConfig) error {
	for _, script := range AllScripts() {
		entry, ok := c[script]
		if !ok {
			return fmt.Errorf("missing config for script %q", script)
		}
		if err := ValidateOne(script, entry); err != nil {
			return err
		}
	}
	if len(c) != len(AllScripts()) {
		return fmt.Errorf("unexpected extra scripts in config")
	}
	return nil
}

func checkNumber(script ScriptKey, field string, value, min, max float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) || value < min || value > max {
		return fmt.Errorf("%s.%s = %v out of range [%v, %v]", script, field, value, min, max)
	}
	return nil
}
