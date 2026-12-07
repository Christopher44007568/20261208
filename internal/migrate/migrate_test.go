package migrate

import (
	"encoding/json"
	"testing"

	"example.com/typoadapter/internal/config"
)

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func TestRestoreLinksSourcesAndFlagsUnhandled(t *testing.T) {
	req := LegacyRequest{
		Version: "1.3",
		Values: map[string]json.RawMessage{
			"latin.font_size":    raw(20),
			"arabic.lineHeight":  raw(2.2),
			"cjk.readable-width": raw(45),
			"legacy.kerning":     raw(0.4),
			"latin.measure_ch":   raw("not-a-number"),
			"cjk.font-size":      raw(999),
		},
	}

	report, err := Restore(req)
	if err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	if report.SourceVersion != "1.3" || report.TargetVersion != "2.0" {
		t.Fatalf("unexpected versions: %+v", report)
	}

	bySource := map[string]FieldEntry{}
	for _, d := range report.Diffs {
		bySource[d.Source] = d
	}

	entry := bySource["latin.font_size"]
	if !entry.Applied || entry.Script != "latin" || entry.Field != "fontSizePx" {
		t.Fatalf("valid mapping not applied with source link: %+v", entry)
	}

	invalid := bySource["cjk.font-size"]
	if invalid.Applied {
		t.Fatal("out-of-range legacy value must fall back and be flagged unapplied")
	}
	if report.Config[config.EastAsian].FontSizePx != config.DefaultConfig()[config.EastAsian].FontSizePx {
		t.Fatal("unapplied field must keep the default value")
	}

	if len(report.Unhandled) != 2 {
		t.Fatalf("expected 2 unhandled items, got %d: %+v", len(report.Unhandled), report.Unhandled)
	}
	if err := config.ValidateAll(report.Config); err != nil {
		t.Fatalf("restored config invalid: %v", err)
	}
}

func TestRestoreRequiresVersion(t *testing.T) {
	if _, err := Restore(LegacyRequest{}); err == nil {
		t.Fatal("restore without version must fail")
	}
}
