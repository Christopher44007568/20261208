package migrate

import (
	"encoding/json"
	"fmt"

	"example.com/typoadapter/internal/config"
)

// FieldEntry is one field on the diff list.
type FieldEntry struct {
	// Script and Field identify the target typography field.
	Script string `json:"script"`
	Field  string `json:"field"`
	// Source describes where the value came from in the old version.
	Source string `json:"source"`
	Old    any    `json:"old"`
	New    any    `json:"new"`
	// Applied is false when the legacy value was invalid and a default
	// was substituted, or when the field could not be handled at all.
	Applied bool `json:"applied"`
}

// UnhandledItem records a legacy field that has no mapping.
type UnhandledItem struct {
	Source string `json:"source"`
	Value  any    `json:"value"`
	Reason string `json:"reason"`
}

// Report is the full diff list returned by a restore request.
type Report struct {
	SourceVersion string               `json:"sourceVersion"`
	TargetVersion string               `json:"targetVersion"`
	Diffs         []FieldEntry         `json:"diffs"`
	Unhandled     []UnhandledItem      `json:"unhandled"`
	Config        config.ScriptsConfig `json:"config"`
}

// targetVersion is the schema version produced by this engine.
const targetVersion = "2.0"

// legacyMapping describes how one legacy JSON path maps to a target field.
type legacyMapping struct {
	script config.ScriptKey
	field  string
	apply  func(*config.TypographyConfig, float64) bool
}

// mappings maps a legacy JSON path to its target field.
var mappings = map[string]legacyMapping{
	"latin.font_size":    {config.Latin, "fontSizePx", func(c *config.TypographyConfig, v float64) bool { c.FontSizePx = v; return true }},
	"latin.line_height":  {config.Latin, "lineHeight", func(c *config.TypographyConfig, v float64) bool { c.LineHeight = v; return true }},
	"latin.measure_ch":   {config.Latin, "readableWidthCh", func(c *config.TypographyConfig, v float64) bool { c.ReadableWidthCh = v; return true }},
	"arabic.fontSize":    {config.Arabic, "fontSizePx", func(c *config.TypographyConfig, v float64) bool { c.FontSizePx = v; return true }},
	"arabic.lineHeight":  {config.Arabic, "lineHeight", func(c *config.TypographyConfig, v float64) bool { c.LineHeight = v; return true }},
	"arabic.measure":     {config.Arabic, "readableWidthCh", func(c *config.TypographyConfig, v float64) bool { c.ReadableWidthCh = v; return true }},
	"cjk.font-size":      {config.EastAsian, "fontSizePx", func(c *config.TypographyConfig, v float64) bool { c.FontSizePx = v; return true }},
	"cjk.line-height":    {config.EastAsian, "lineHeight", func(c *config.TypographyConfig, v float64) bool { c.LineHeight = v; return true }},
	"cjk.readable-width": {config.EastAsian, "readableWidthCh", func(c *config.TypographyConfig, v float64) bool { c.ReadableWidthCh = v; return true }},
}

// LegacyRequest is the payload accepted by the restore endpoint.
type LegacyRequest struct {
	Version string                     `json:"version"`
	Values  map[string]json.RawMessage `json:"values"`
}

// Restore converts an old-version config into the current schema and
// produces a diff list linking every change to its source plus unhandled
// items. Invalid legacy values fall back to defaults and are flagged.
func Restore(req LegacyRequest) (Report, error) {
	if req.Version == "" {
		return Report{}, fmt.Errorf("legacy payload requires a version field")
	}
	next := config.DefaultConfig()
	report := Report{
		SourceVersion: req.Version,
		TargetVersion: targetVersion,
		Diffs:         []FieldEntry{},
		Unhandled:     []UnhandledItem{},
	}

	for path, raw := range req.Values {
		mapping, ok := mappings[path]
		if !ok {
			report.Unhandled = append(report.Unhandled, UnhandledItem{
				Source: path,
				Value:  decodeRaw(raw),
				Reason: "no mapping exists in the current typography schema",
			})
			continue
		}
		var number float64
		if err := json.Unmarshal(raw, &number); err != nil {
			report.Unhandled = append(report.Unhandled, UnhandledItem{
				Source: path,
				Value:  decodeRaw(raw),
				Reason: "legacy value is not numeric: " + err.Error(),
			})
			continue
		}
		entry := next[mapping.script]
		before := entry
		mapping.apply(&entry, number)
		applied := config.ValidateOne(mapping.script, entry) == nil
		if !applied {
			entry = before
		} else {
			next[mapping.script] = entry
		}
		report.Diffs = append(report.Diffs, FieldEntry{
			Script:  string(mapping.script),
			Field:   mapping.field,
			Source:  path,
			Old:     number,
			New:     fieldValue(entry, mapping.field),
			Applied: applied,
		})
	}
	report.Config = next
	return report, nil
}

func decodeRaw(raw json.RawMessage) any {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	return v
}

func fieldValue(c config.TypographyConfig, field string) float64 {
	switch field {
	case "fontSizePx":
		return c.FontSizePx
	case "lineHeight":
		return c.LineHeight
	default:
		return c.ReadableWidthCh
	}
}
