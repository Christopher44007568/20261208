package config

import "testing"

func TestValidateOneRejectsOutOfRange(t *testing.T) {
	def := DefaultConfig()[Latin]
	bad := def
	bad.LineHeight = 5
	err := ValidateOne(Latin, bad)
	if err == nil {
		t.Fatal("expected error for line height 5")
	}
	if got := err.Error(); got != "latin.lineHeight = 5 out of range [1, 3]" {
		t.Fatalf("unexpected field path in error: %q", got)
	}
}

func TestValidateAllRejectsMissingAndExtra(t *testing.T) {
	def := DefaultConfig()
	delete(def, Arabic)
	if err := ValidateAll(def); err == nil {
		t.Fatal("expected error for missing arabic")
	}

	withExtra := DefaultConfig()
	withExtra["runes"] = withExtra[Latin]
	if err := ValidateAll(withExtra); err == nil {
		t.Fatal("expected error for extra script")
	}
}

func TestDefaultConfigHasIndependentScales(t *testing.T) {
	def := DefaultConfig()
	if def[Latin].FontSizePx == def[EastAsian].FontSizePx {
		t.Fatal("latin and CJK must use independent font sizes")
	}
	if def[Arabic].LineHeight <= def[Latin].LineHeight {
		t.Fatal("arabic line height should exceed latin for tall glyph forms")
	}
}
