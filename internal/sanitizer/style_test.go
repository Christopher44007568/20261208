package sanitizer

import (
	"strings"
	"testing"
)

func TestFilterStyleKeepsSafeDeclarations(t *testing.T) {
	raw := "color: red; font-size: 12pt; text-align: center"
	got, report := FilterStyle(raw)
	if report.Kept != 3 || report.Removed != 0 {
		t.Fatalf("report = %+v, want 3 kept", report)
	}
	for _, fragment := range []string{"color: red", "font-size: 12pt", "text-align: center"} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("output %q missing %q", got, fragment)
		}
	}
}

func TestFilterStyleDropsOfficeAndDangerousDeclarations(t *testing.T) {
	raw := "mso-ascii-theme-font: minor-latin; position: fixed; " +
		"background: url(javascript:alert(1)); width: expression(alert(1)); " +
		"behavior: url(x.htc); --custom: red; font-weight: bold"
	got, report := FilterStyle(raw)
	if !strings.Contains(got, "font-weight: bold") {
		t.Fatalf("safe declaration lost: %q", got)
	}
	for _, banned := range []string{"mso-", "position", "javascript", "expression", "behavior", "--custom"} {
		if strings.Contains(got, banned) {
			t.Fatalf("banned style survived %q: %s", got, banned)
		}
	}
	if report.Removed != 6 {
		t.Fatalf("removed = %d, want 6 (report %+v)", report.Removed, report)
	}
}

func TestFilterStyleHandlesSemicolonsInValues(t *testing.T) {
	got, report := FilterStyle(`font-family: "Arial; Sans", sans-serif; color: #000`)
	if report.Kept != 2 || strings.Contains(got, "mso-") {
		t.Fatalf("unexpected output %q report %+v", got, report)
	}
}
