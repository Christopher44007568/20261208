package reltime

import (
	"fmt"
	"sort"
	"time"
)

var (
	localeRegistry = map[string]localePack{}
	localeOrder    = []string{}
)

func registerLocale(p localePack) {
	localeRegistry[p.ID] = p
	localeOrder = append(localeOrder, p.ID)
}

func Locales() []string {
	out := append([]string(nil), localeOrder...)
	sort.Strings(out)
	return out
}

func pluralCategory(rule string, count int64) (string, bool) {
	n := count
	if n < 0 {
		n = -n
	}
	switch rule {
	case "zh", "ja", "ko":
		return "other", true
	case "en", "de", "es":
		if n == 1 {
			return "one", true
		}
		return "other", true
	case "fr":
		if n <= 1 {
			return "one", true
		}
		return "other", true
	case "ru", "xx-incomplete":
		switch {
		case n%10 == 1 && n%100 != 11:
			return "one", true
		case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
			return "few", true
		default:
			return "many", true
		}
	case "ar":
		switch {
		case n == 0:
			return "zero", true
		case n == 1:
			return "one", true
		case n == 2:
			return "two", true
		case n%100 >= 3 && n%100 <= 10:
			return "few", true
		case n%100 >= 11 && n%100 <= 99:
			return "many", true
		default:
			return "other", true
		}
	default:
		return "", false
	}
}

func parseTime(value string, zone *time.Location) (time.Time, error) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, value, zone); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid time %q", value)
}

func Evaluate(refValue, targetValue, timezone string, locales []string) (EvaluateResponse, error) {
	if timezone == "" {
		timezone = DefaultTZ
	}
	zone, err := time.LoadLocation(timezone)
	if err != nil {
		return EvaluateResponse{}, fmt.Errorf("unknown timezone %q", timezone)
	}
	ref, err := parseTime(refValue, zone)
	if err != nil {
		return EvaluateResponse{}, err
	}
	target, err := parseTime(targetValue, zone)
	if err != nil {
		return EvaluateResponse{}, err
	}
	delta := int64(target.Sub(ref).Seconds())
	bucket, unit, count, entry, next := bucketFor(delta)
	direction := directionFor(delta)
	abs := clipSeconds(delta)
	boundary := Boundary{
		EntrySeconds:    entry,
		NextSeconds:     next,
		AtEntryBoundary: abs == int64(entry) && entry != 0,
		AtNextBoundary:  next != 0 && abs == int64(next),
	}
	if len(locales) == 0 {
		locales = Locales()
	}

	response := EvaluateResponse{
		Version:       requestVersion(ref, target, timezone, locales),
		EngineVersion: EngineVersion,
		Contract:      Contract,
		ReferenceTime: ref.In(zone).Format(time.RFC3339),
		TargetTime:    target.In(zone).Format(time.RFC3339),
		Timezone:      timezone,
	}
	for _, locale := range locales {
		result := evaluateOne(locale, ref, target, zone, timezone, delta, direction, bucket, unit, count, boundary)
		if result.Status == "missing_data" {
			response.MissingCount++
		}
		if result.Fallback != nil && result.Fallback.Used {
			response.FallbackCount++
		}
		response.Results = append(response.Results, result)
	}
	return response, nil
}

func evaluateOne(locale string, ref, target time.Time, zone *time.Location, timezone string, delta int64, direction, bucket, unit string, count int64, boundary Boundary) Result {
	result := Result{
		Status:        "ok",
		Locale:        locale,
		ReferenceTime: ref.In(zone).Format(time.RFC3339),
		TargetTime:    target.In(zone).Format(time.RFC3339),
		Timezone:      timezone,
		DeltaSeconds:  delta,
		Direction:     direction,
		Bucket:        bucket,
		Unit:          unit,
		Count:         count,
		Boundary:      boundary,
		Source:        "go-engine",
	}
	pack, ok := localeRegistry[locale]
	if !ok {
		result.Status = "missing_data"
		result.Text = nil
		result.Error = &EngineError{
			Code:    "LOCALE_DATA_MISSING",
			Message: fmt.Sprintf("locale pack %q is not present in the simulator dataset", locale),
		}
		return result
	}

	result.PluralRuleID = pack.RuleID
	category, knownRule := pluralCategory(pack.RuleID, count)
	if !knownRule {
		fallbackPack, fallbackOK := localeRegistry["en-US"]
		if !fallbackOK {
			result.Status = "missing_data"
			result.Text = nil
			result.Error = &EngineError{Code: "PLURAL_RULE_MISSING", Message: "no fallback locale is registered"}
			return result
		}
		category, _ = pluralCategory("en", count)
		text := renderText(fallbackPack, unit, direction, count, category)
		result.PluralCategory = category
		result.Text = &text
		result.DateText = fallbackPack.dateText(target.In(zone))
		detail := fmt.Sprintf("plural rule %q is not registered for %s; rendering with en-US", pack.RuleID, locale)
		result.Fallback = &Fallback{
			Used: true, Reason: "unknown_plural_rule",
			FallbackLocale: "en-US", Detail: detail,
		}
		return result
	}

	result.PluralCategory = category
	text := renderText(pack, unit, direction, count, category)
	if text == "" && unit != "second" && !(unit == "day" && count == 1) {
		other := renderText(pack, unit, direction, count, "other")
		detail := fmt.Sprintf("%s %s/%s has no form for plural category %q; using \"other\"", locale, unit, direction, category)
		result.Text = &other
		result.Fallback = &Fallback{
			Used: true, Reason: "missing_plural_form",
			RequestedCategory: category, ResolvedCategory: "other",
			MissingCategory: category, Detail: detail,
		}
	} else {
		result.Text = &text
	}
	result.DateText = pack.dateText(target.In(zone))
	return result
}

func requestVersion(ref, target time.Time, timezone string, locales []string) string {
	joined := ref.UTC().Format(time.RFC3339Nano) + "|" + target.UTC().Format(time.RFC3339Nano) + "|" + timezone
	for _, locale := range locales {
		joined += "|" + locale
	}
	return EngineVersion + "-" + shortHash(joined)
}

func shortHash(input string) string {
	var hash uint64 = 14695981039346656037
	for i := 0; i < len(input); i++ {
		hash ^= uint64(input[i])
		hash *= 1099511628211
	}
	return fmt.Sprintf("%08x", uint32(hash))
}
