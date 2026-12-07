package engine

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"phoneinput/internal/rules"
)

func ptr(i int) *int { return &i }

func TestUSTypingGroupsAndCaret(t *testing.T) {
	cases := []struct {
		raw, want string
		caret     int
		wantCaret int
	}{
		{"2", "+1 2", 1, 4},
		{"212", "+1 212", 3, 6},
		{"212555", "+1 212 555", 6, 10},
		{"2125550199", "+1 212 555 0199", 10, 15},
	}
	for _, c := range cases {
		res := Format(Request{Region: "US", RawText: c.raw, Caret: ptr(c.caret), Source: "type"})
		if res.Formatted != c.want {
			t.Fatalf("raw %q: got %q want %q", c.raw, res.Formatted, c.want)
		}
		if *res.Caret != c.wantCaret {
			t.Fatalf("raw %q caret: got %d want %d", c.raw, *res.Caret, c.wantCaret)
		}
	}
}

func TestInternationalAndTrunkPrefix(t *testing.T) {
	res := Format(Request{Region: "CN", RawText: "+86 138 0013 8000", Caret: ptr(16), Source: "paste"})
	if res.National != "13800138000" || res.PrefixStripped != "+86" {
		t.Fatalf("got national=%q prefix=%q", res.National, res.PrefixStripped)
	}
	if res.Formatted != "+86 138 0013 8000" {
		t.Fatalf("formatted = %q", res.Formatted)
	}

	res = Format(Request{Region: "GB", RawText: "07911 123456", Caret: ptr(12), Source: "type"})
	if res.National != "7911123456" || res.PrefixStripped != "0" {
		t.Fatalf("trunk strip failed: %q / %q", res.National, res.PrefixStripped)
	}
	if res.Formatted != "+44 7911 123 456" {
		t.Fatalf("formatted = %q", res.Formatted)
	}
}

func TestTruncationAndUnprocessed(t *testing.T) {
	res := Format(Request{Region: "US", RawText: "21255501999", Caret: ptr(11), Source: "paste"})
	if !res.Truncated || res.National != "2125550199" {
		t.Fatalf("expected truncation, got %+v", res)
	}
	if len(res.Unprocessed) != 1 || res.Unprocessed[0] != 10 {
		t.Fatalf("unprocessed = %v", res.Unprocessed)
	}
	// Spaces inside pasted text are always reported as unprocessed.
	res = Format(Request{Region: "US", RawText: "212 555", Caret: ptr(7), Source: "paste"})
	if !reflect.DeepEqual(res.Unprocessed, []int{3}) {
		t.Fatalf("unprocessed = %v", res.Unprocessed)
	}
}

func TestUnknownRegionConservativeFallback(t *testing.T) {
	_, known := rules.Lookup("ZZ")
	if known {
		t.Fatal("unknown region must report known=false")
	}
	res := Format(Request{Region: "ZZ", RawText: "+99 123 456", Caret: ptr(11), Source: "paste"})
	if res.Known || res.Formatted != "99123456" {
		t.Fatalf("fallback must not invent prefix/separators: %+v", res)
	}
	if *res.Caret != 8 {
		t.Fatalf("fallback caret = %d, want 8", *res.Caret)
	}
}

func TestCaretNilStaysDistinctFromZero(t *testing.T) {
	withoutCaret := Format(Request{Region: "US", RawText: "212"})
	if withoutCaret.Caret != nil {
		t.Fatal("absent caret must stay nil")
	}
	encoded, err := json.Marshal(withoutCaret)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) == "" || !strings.Contains(string(encoded), `"caret":null`) {
		t.Fatalf("nil caret must encode as null, got %s", encoded)
	}

	withZero := Format(Request{Region: "US", RawText: "212", Caret: ptr(0)})
	if withZero.Caret == nil || *withZero.Caret != 2 {
		t.Fatalf("caret at zero must map before the first national digit, got %v", withZero.Caret)
	}
}

func TestDiffProvenance(t *testing.T) {
	res := Format(Request{Region: "US", RawText: "2125550199", Source: "backspace"})
	if res.Source != "backspace" {
		t.Fatalf("source = %q", res.Source)
	}
	// Rendered "+1 212 555 0199" (15 chars) adds "+1" plus three spaces.
	if res.InsertedChars != 5 || res.DroppedChars != 0 {
		t.Fatalf("diff = +%d/-%d", res.InsertedChars, res.DroppedChars)
	}
}

func TestEmptyInput(t *testing.T) {
	res := Format(Request{Region: "CN", RawText: "", Caret: ptr(0)})
	if res.Formatted != "+86" || *res.Caret != 3 {
		t.Fatalf("empty input rendered %q caret %v", res.Formatted, res.Caret)
	}
}
