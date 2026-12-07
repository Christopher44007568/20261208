package reltime

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func resultAt(reference, timezone string, offset int64, locale string) Result {
	zone, _ := time.LoadLocation(timezone)
	ref, _ := time.Parse(time.RFC3339, reference)
	target := ref.Add(time.Duration(offset) * time.Second).In(zone)
	response, _ := Evaluate(reference, target.Format(time.RFC3339), timezone, []string{locale})
	if len(response.Results) == 0 {
		return Result{Status: "invalid_request"}
	}
	return response.Results[0]
}

func resultText(r Result) string {
	if r.Text == nil {
		return "<nil>"
	}
	return *r.Text
}

func validate(report Report) []Check {
	checks := []Check{}
	emptyText := 0
	futureViolations := 0
	pastMarkers := []string{"ago", "назад", "前", "قبل", "il y a", "vor ", "hace "}
	for _, item := range report.Cases {
		if item.Status == "ok" && (item.Text == nil || strings.TrimSpace(*item.Text) == "") {
			emptyText++
		}
		if item.Status == "ok" && item.DeltaSeconds > 0 {
			text := resultText(item)
			if item.Direction != "future" {
				futureViolations++
			}
			for _, marker := range pastMarkers {
				if strings.Contains(strings.ToLower(text), marker) {
					futureViolations++
					break
				}
			}
		}
	}

	m59 := resultAt(report.ReferenceTime, report.Timezone, -59, "zh-CN")
	m60 := resultAt(report.ReferenceTime, report.Timezone, -60, "zh-CN")
	h3599 := resultAt(report.ReferenceTime, report.Timezone, -3599, "en-US")
	h3600 := resultAt(report.ReferenceTime, report.Timezone, -3600, "en-US")
	d86399 := resultAt(report.ReferenceTime, report.Timezone, -86399, "zh-CN")
	d86400 := resultAt(report.ReferenceTime, report.Timezone, -86400, "zh-CN")
	ru120 := resultAt(report.ReferenceTime, report.Timezone, -120, "ru-RU")
	ru300 := resultAt(report.ReferenceTime, report.Timezone, -300, "ru-RU")
	ru1260 := resultAt(report.ReferenceTime, report.Timezone, -1260, "ru-RU")
	ru60 := resultAt(report.ReferenceTime, report.Timezone, -60, "ru-RU")
	ar120 := resultAt(report.ReferenceTime, report.Timezone, -120, "ar-SA")
	ar180 := resultAt(report.ReferenceTime, report.Timezone, -180, "ar-SA")
	ar660 := resultAt(report.ReferenceTime, report.Timezone, -660, "ar-SA")
	en60 := resultAt(report.ReferenceTime, report.Timezone, -60, "en-US")
	en120 := resultAt(report.ReferenceTime, report.Timezone, -120, "en-US")
	xx180 := resultAt(report.ReferenceTime, report.Timezone, -180, "xx-YY")
	zz180 := resultAt(report.ReferenceTime, report.Timezone, -180, "zz-ZZ")
	missing := buildDataGap(report.ReferenceTime, report.Timezone)

	checks = append(checks, Check{"ok-cases-have-text", "成功结果必须包含非空 text", emptyText == 0, fmt.Sprintf("ok cases with empty text: %d", emptyText)})
	checks = append(checks, Check{"future-never-past", "未来时间方向必须为 future 且使用未来句式", futureViolations == 0, fmt.Sprintf("future violations: %d", futureViolations)})
	checks = append(checks, Check{"boundary-60s-just-to-minute", "60 秒边界：-59s 刚刚，-60s 进入分钟且落在入口边界",
		m59.Bucket == "just" && m60.Bucket == "minute" && m60.Count == 1 && m60.Boundary.AtEntryBoundary,
		fmt.Sprintf("-59s=%s/%q; -60s=%s count=%d atEntry=%t text=%q", m59.Bucket, resultText(m59), m60.Bucket, m60.Count, m60.Boundary.AtEntryBoundary, resultText(m60))})
	checks = append(checks, Check{"boundary-3600s-minute-to-hour", "3600 秒边界：-3599s 为 59 分钟，-3600s 为 1 小时",
		h3599.Bucket == "minute" && h3599.Count == 59 && h3600.Bucket == "hour" && h3600.Count == 1,
		fmt.Sprintf("-3599s=%s/%d; -3600s=%s/%d text=%q", h3599.Bucket, h3599.Count, h3600.Bucket, h3600.Count, resultText(h3600))})
	checks = append(checks, Check{"boundary-86400s-hour-to-date", "86400 秒边界：-86399s 为 23 小时，-86400s 为“昨天”",
		d86399.Bucket == "hour" && d86399.Count == 23 && d86400.Bucket == "day" && d86400.Count == 1,
		fmt.Sprintf("-86399s=%s/%d; -86400s text=%q date=%q", d86399.Bucket, d86399.Count, resultText(d86400), d86400.DateText)})
	checks = append(checks, Check{"plural-ru-category-changes", "俄语复数类别 one/few/many 变化时表达同步重算",
		ru120.PluralCategory == "few" && ru300.PluralCategory == "many" && ru1260.PluralCategory == "one" && ru60.PluralCategory == "one",
		fmt.Sprintf("-120=%s/%q; -300=%s/%q; -1260=%s/%q; -60=%s/%q", ru120.PluralCategory, resultText(ru120), ru300.PluralCategory, resultText(ru300), ru1260.PluralCategory, resultText(ru1260), ru60.PluralCategory, resultText(ru60))})
	checks = append(checks, Check{"plural-ar-dual-few-many", "阿拉伯语 two/few/many 类别与词形",
		ar120.PluralCategory == "two" && ar180.PluralCategory == "few" && ar660.PluralCategory == "many",
		fmt.Sprintf("-120=%q(%s) -180=%q(%s) -660=%q(%s)", resultText(ar120), ar120.PluralCategory, resultText(ar180), ar180.PluralCategory, resultText(ar660), ar660.PluralCategory)})
	checks = append(checks, Check{"plural-en-one-other", "英语 one/other 复数词形",
		en60.PluralCategory == "one" && en120.PluralCategory == "other",
		fmt.Sprintf("-60=%q; -120=%q", resultText(en60), resultText(en120))})
	checks = append(checks, Check{"fallback-missing-plural-form", "缺失复数词形时明确回退到 other 并标注原因",
		xx180.Fallback != nil && xx180.Fallback.Used && xx180.Fallback.Reason == "missing_plural_form" && xx180.PluralCategory == "few",
		fmt.Sprintf("category=%s text=%q fallback=%+v", xx180.PluralCategory, resultText(xx180), xx180.Fallback)})
	checks = append(checks, Check{"fallback-unknown-rule", "缺少复数规则时明确回退 en-US",
		zz180.Fallback != nil && zz180.Fallback.Reason == "unknown_plural_rule" && zz180.Fallback.FallbackLocale == "en-US",
		fmt.Sprintf("%q fallback=%+v", resultText(zz180), zz180.Fallback)})
	checks = append(checks, Check{"missing-data-no-fabrication", "缺数据条目返回 missing_data 且 text=null",
		missing.Status == "missing_data" && missing.Text == nil && missing.Error != nil,
		fmt.Sprintf("status=%s text=%s error=%+v", missing.Status, resultText(missing), missing.Error)})

	original := map[string]string{}
	for _, locale := range []string{"zh-CN", "en-US", "ru-RU", "ar-SA", "xx-YY"} {
		original[locale] = resultText(resultAt(report.ReferenceTime, report.Timezone, -180, locale))
	}
	payload, _ := json.Marshal(original)
	restored := map[string]string{}
	_ = json.Unmarshal(payload, &restored)
	same := true
	seen := 0
	for locale, text := range original {
		again := resultText(resultAt(report.ReferenceTime, report.Timezone, -180, locale))
		if restored[locale] != text || text != again {
			same = false
		}
		seen++
	}
	checks = append(checks, Check{"refresh-roundtrip-consistent", "检查点序列化→恢复→重算结果与原始一致", same, fmt.Sprintf("restored %d locale results, all texts identical", seen)})

	before := resultAt(report.ReferenceTime, report.Timezone, -7, "zh-CN")
	zone, _ := time.LoadLocation(report.Timezone)
	ref, _ := time.Parse(time.RFC3339, report.ReferenceTime)
	shiftedRef := ref.Add(70 * time.Second)
	shiftedTarget := ref.Add(-7 * time.Second)
	afterResponse, _ := Evaluate(shiftedRef.In(zone).Format(time.RFC3339), shiftedTarget.In(zone).Format(time.RFC3339), report.Timezone, []string{"zh-CN"})
	after := afterResponse.Results[0]
	checks = append(checks, Check{"reference-change-recomputes", "基准时间变化后全部结果同步重算",
		after.Bucket == "minute" && after.Count == 1 && after.DeltaSeconds == -77,
		fmt.Sprintf("before=%s/%q; after ref+70s delta=%d bucket=%s text=%q", before.Bucket, resultText(before), after.DeltaSeconds, after.Bucket, resultText(after))})
	return checks
}

func summarize(report Report) Summary {
	summary := Summary{TotalCases: len(report.Cases)}
	for _, item := range report.Cases {
		switch item.Status {
		case "ok":
			summary.OK++
		case "missing_data":
			summary.MissingData++
		default:
			summary.InvalidRequest++
		}
		if item.Fallback != nil && item.Fallback.Used {
			summary.WithFallback++
		}
	}
	for _, sweep := range report.Sweeps {
		summary.TotalEvents += len(sweep.Events)
	}
	for _, check := range report.Checks {
		if check.OK {
			summary.ChecksPassed++
		} else {
			summary.ChecksFailed++
		}
	}
	return summary
}
