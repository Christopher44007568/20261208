package reltime

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const testReference = "2026-12-08T12:00:00+08:00"

func evaluateOffset(t *testing.T, offset int64, locale string) Result {
	t.Helper()
	zone, err := time.LoadLocation(DefaultTZ)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := parseTime(testReference, zone)
	if err != nil {
		t.Fatal(err)
	}
	target := ref.Add(time.Duration(offset) * time.Second).In(zone).Format("2006-01-02T15:04:05-07:00")
	response, err := Evaluate(testReference, target, DefaultTZ, []string{locale})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Results) != 1 {
		t.Fatalf("expected one result, got %d", len(response.Results))
	}
	return response.Results[0]
}

func TestBoundaryBucketsAndDirection(t *testing.T) {
	tests := []struct {
		offset    int64
		bucket    string
		direction string
		count     int64
	}{
		{-59, "just", "past", 0},
		{-60, "minute", "past", 1},
		{-3599, "minute", "past", 59},
		{-3600, "hour", "past", 1},
		{-86399, "hour", "past", 23},
		{-86400, "day", "past", 1},
		{0, "just", "now", 0},
		{5, "just", "future", 0},
		{60, "minute", "future", 1},
		{3600, "hour", "future", 1},
		{86400, "day", "future", 1},
	}
	for _, test := range tests {
		result := evaluateOffset(t, test.offset, "zh-CN")
		if result.Bucket != test.bucket || result.Direction != test.direction || result.Count != test.count {
			t.Errorf("offset %d: got %s/%s/%d, want %s/%s/%d", test.offset, result.Bucket, result.Direction, result.Count, test.bucket, test.direction, test.count)
		}
	}
	m60 := evaluateOffset(t, -60, "zh-CN")
	if !m60.Boundary.AtEntryBoundary {
		t.Error("-60s should be marked at the minute entry boundary")
	}
}

func TestPluralCategoriesAcrossLocales(t *testing.T) {
	tests := []struct {
		locale   string
		offset   int64
		category string
		text     string
	}{
		{"en-US", -60, "one", "1 minute ago"},
		{"en-US", -120, "other", "2 minutes ago"},
		{"ru-RU", -120, "few", "2 минуты назад"},
		{"ru-RU", -300, "many", "5 минут назад"},
		{"ru-RU", -1260, "one", "21 минута назад"},
		{"ar-SA", -120, "two", "قبل 2 دقيقتان"},
		{"ar-SA", -180, "few", "قبل 3 دقائق"},
		{"ar-SA", -660, "many", "قبل 11 دقيقة"},
	}
	for _, test := range tests {
		result := evaluateOffset(t, test.offset, test.locale)
		if result.PluralCategory != test.category || result.Text == nil || *result.Text != test.text {
			t.Errorf("%s offset %d: got %s/%q, want %s/%q", test.locale, test.offset, result.PluralCategory, resultText(result), test.category, test.text)
		}
	}
}

func TestFutureNeverUsesPastDirectionOrPhrase(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en-US", "ja-JP", "ru-RU", "ar-SA", "es-ES", "zz-ZZ"} {
		result := evaluateOffset(t, 10800, locale)
		if result.Direction != "future" {
			t.Fatalf("%s: expected future, got %s", locale, result.Direction)
		}
		if result.Text == nil {
			t.Fatalf("%s: future result has no text", locale)
		}
	}
}

func TestFallbacksAreExplicit(t *testing.T) {
	xx := evaluateOffset(t, -180, "xx-YY")
	if xx.Fallback == nil || xx.Fallback.Reason != "missing_plural_form" {
		t.Fatalf("xx-YY should report missing plural form: %+v", xx.Fallback)
	}
	if xx.Fallback.RequestedCategory != "few" || xx.Fallback.ResolvedCategory != "other" {
		t.Fatalf("unexpected plural fallback: %+v", xx.Fallback)
	}

	zz := evaluateOffset(t, -180, "zz-ZZ")
	if zz.Fallback == nil || zz.Fallback.Reason != "unknown_plural_rule" || zz.Fallback.FallbackLocale != "en-US" {
		t.Fatalf("zz-ZZ should fall back to en-US: %+v", zz.Fallback)
	}
	if zz.Text == nil || !strings.Contains(*zz.Text, "minutes ago") {
		t.Fatalf("zz-ZZ fallback text = %q", resultText(zz))
	}
}

func TestMissingLocaleDoesNotFabricateText(t *testing.T) {
	result := evaluateOffset(t, -180, "qq-QQ")
	if result.Status != "missing_data" {
		t.Fatalf("status = %s, want missing_data", result.Status)
	}
	if result.Text != nil {
		t.Fatalf("missing data must not fabricate text: %q", *result.Text)
	}
	if result.Error == nil || result.Error.Code != "LOCALE_DATA_MISSING" {
		t.Fatalf("expected LOCALE_DATA_MISSING, got %+v", result.Error)
	}
}

func TestReferenceChangeRecomputes(t *testing.T) {
	before := evaluateOffset(t, -7, "zh-CN")
	target := "2026-12-08T11:59:53+08:00"
	response, err := Evaluate("2026-12-08T12:01:10+08:00", target, DefaultTZ, []string{"zh-CN"})
	if err != nil {
		t.Fatal(err)
	}
	after := response.Results[0]
	if before.Bucket != "just" || after.Bucket != "minute" || after.Count != 1 {
		t.Fatalf("reference change did not recompute: before=%s after=%s/%d", before.Bucket, after.Bucket, after.Count)
	}
}

func TestSimulatorContractAndChecks(t *testing.T) {
	report, err := Simulate(testReference, DefaultTZ)
	if err != nil {
		t.Fatal(err)
	}
	if report.Contract != Contract || report.SchemaVersion != SchemaVersion {
		t.Fatalf("unexpected contract: %s/%d", report.Contract, report.SchemaVersion)
	}
	if report.Summary.TotalCases != 573 {
		t.Fatalf("total cases = %d, want 573", report.Summary.TotalCases)
	}
	if report.Summary.ChecksFailed != 0 || report.Summary.ChecksPassed != 13 {
		t.Fatalf("checks passed/failed = %d/%d", report.Summary.ChecksPassed, report.Summary.ChecksFailed)
	}
	if report.Summary.MissingData != 1 || report.Summary.WithFallback == 0 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
	if _, err := json.Marshal(report); err != nil {
		t.Fatalf("report is not JSON serializable: %v", err)
	}
}
