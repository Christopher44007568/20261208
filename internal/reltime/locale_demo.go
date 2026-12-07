package reltime

import "time"

func init() {
	registerLocale(localePack{
		ID: "xx-YY", RuleID: "xx-incomplete",
		JustPast: "JUST", Now: "NOW", JustFuture: "SOON",
		Yesterday: "YESTERDAY", Tomorrow: "TOMORROW",
		PastTemplate: "%d %s ago", FutureTemplate: "in %d %s",
		Units: map[string]map[string]string{
			"minute": {"one": "unit-one", "other": "unit-other"},
			"hour":   {"one": "unit-one", "other": "unit-other"},
			"day":    {"one": "unit-one", "other": "unit-other"},
		},
	})
	registerLocale(localePack{
		ID: "zz-ZZ", RuleID: "zz-missing", FallbackLocale: "en-US",
		JustPast: "just now", Now: "now", JustFuture: "in a moment",
		Yesterday: "Yesterday", Tomorrow: "Tomorrow",
		PastTemplate: "%d %s ago", FutureTemplate: "in %d %s",
		Units: map[string]map[string]string{
			"minute": forms("minute", "minutes", "minutes", "minutes"),
			"hour":   forms("hour", "hours", "hours", "hours"),
			"day":    forms("day", "days", "days", "days"),
		},
		DateFormat: func(t time.Time) string { return t.Format("January 2, 2006") },
	})
}
