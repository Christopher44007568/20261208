package bidi

import (
	"strings"
	"testing"
)

const sample = "مرحبا، هذا نص Latin mixed مع العربية"

func TestBracketInsertAndUndoExact(t *testing.T) {
	start := strings.Index(sample, "Latin")
	startRunes := len([]rune(sample[:start]))
	endRunes := startRunes + len([]rune("Latin mixed"))

	got, err := Apply(sample, startRunes, endRunes, Rule{
		Kind: KindBracket, Bracket: "()", Direction: LTR,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Added {
		t.Fatal("expected bracket insertion")
	}
	if !strings.HasPrefix(got.Text, sample[:start]+string(LRI)+"(") {
		t.Fatalf("unexpected prefix: %q", got.Text)
	}
	if !strings.Contains(got.Text, ")"+string(PDI)) {
		t.Fatalf("missing closing isolate: %q", got.Text)
	}
	if got.CopyText != strings.ReplaceAll(strings.ReplaceAll(got.Text, string(LRI), ""), string(PDI), "") {
		t.Fatalf("copy text should be logical text without controls: %q", got.CopyText)
	}

	restored, err := Revert(got.Text, got.Undo)
	if err != nil {
		t.Fatal(err)
	}
	if restored != sample {
		t.Fatalf("undo must restore byte-exact text:\nwant %q\n got %q", sample, restored)
	}
	if CountControls(restored) != 0 {
		t.Fatalf("generated controls survived undo: %q", restored)
	}
}

func TestRepeatedSameRuleDoesNotDuplicateIsolates(t *testing.T) {
	start := strings.Index(sample, "Latin")
	startRunes := len([]rune(sample[:start]))
	endRunes := startRunes + len([]rune("Latin"))
	rule := Rule{Kind: KindBracket, Bracket: "()", Direction: Auto}

	first, err := Apply(sample, startRunes, endRunes, rule)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Added {
		t.Fatal("first application should add")
	}

	// The caller now selects the visible content, whose offsets include the
	// generated prefix. Apply must recognize the existing wrapper.
	nextStart := startRunes + 2
	nextEnd := nextStart + len([]rune("Latin"))
	second, err := Apply(first.Text, nextStart, nextEnd, rule)
	if err != nil {
		t.Fatal(err)
	}
	if second.Added {
		t.Fatalf("second application duplicated wrapper: %q", second.Text)
	}
	if second.Text != first.Text {
		t.Fatalf("skipped application changed text: %q", second.Text)
	}
	if CountControls(second.Text) != CountControls(first.Text) {
		t.Fatalf("controls accumulated: %d -> %d", CountControls(first.Text), CountControls(second.Text))
	}
	if len(second.Skipped) == 0 {
		t.Fatal("skipped content must be recorded for recoverability")
	}

	// A caller may reuse the original offsets after the first insertion. That
	// range now intersects the existing wrapper and must still be a no-op.
	stale, err := Apply(first.Text, startRunes, endRunes, rule)
	if err != nil {
		t.Fatal(err)
	}
	if stale.Added || CountControls(stale.Text) != CountControls(first.Text) {
		t.Fatalf("stale offsets duplicated isolation: %q", stale.Text)
	}
}

func TestCommaRepeatAtCaret(t *testing.T) {
	rule := Rule{Kind: KindComma, Comma: "،", Direction: RTL}
	first, err := Apply(sample, 0, 0, rule)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Apply(first.Text, 0, 3, rule)
	if err != nil {
		t.Fatal(err)
	}
	if second.Added {
		t.Fatalf("consecutive comma duplicated isolates: %q", second.Text)
	}
}

func TestNestedRulesUndoOneLayer(t *testing.T) {
	start := 0
	end := len([]rune(sample))
	quote, err := Apply(sample, start, end, Rule{Kind: KindQuote, Quote: "curly", Direction: RTL})
	if err != nil {
		t.Fatal(err)
	}
	bracket, err := Apply(quote.Text, start, end+4, Rule{Kind: KindBracket, Bracket: "[]", Direction: LTR})
	if err != nil {
		t.Fatal(err)
	}
	if !bracket.Added {
		t.Fatal("outer rule should apply")
	}
	restored, err := Revert(bracket.Text, bracket.Undo)
	if err != nil {
		t.Fatal(err)
	}
	if restored != quote.Text {
		t.Fatalf("inner layer lost:\nwant %q\n got %q", quote.Text, restored)
	}
	if len(bracket.Skipped) == 0 {
		t.Fatal("inner isolated content should be recorded as skipped")
	}
}

func TestCopyTextIsSemanticAndControlFree(t *testing.T) {
	input := "abc\u200f" + string(FSI) + "عربي" + string(PDI) + "\u202edef"
	if got := StripControls(input); got != "abcعربيdef" {
		t.Fatalf("unexpected semantic text: %q", got)
	}
}

func TestInvalidRulesAndSelections(t *testing.T) {
	if _, err := Apply(sample, 0, 1000, Rule{Kind: KindBracket}); err != ErrSelection {
		t.Fatalf("wrong selection error: %v", err)
	}
	if _, err := Apply(sample, 0, 1, Rule{Kind: KindBracket, Bracket: "<>"}); err == nil {
		t.Fatal("expected unsupported bracket error")
	}
	if _, err := Apply(sample, 0, 0, Rule{Kind: KindComma, Comma: ";"}); err == nil {
		t.Fatal("expected unsupported comma error")
	}
}
