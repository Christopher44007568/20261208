package reltime

import (
	"fmt"
	"sort"
	"time"
)

type SweepEvent struct {
	Locale          string            `json:"locale"`
	AtOffsetSeconds int64             `json:"atOffsetSeconds"`
	Kind            string            `json:"kind"`
	From            map[string]string `json:"from"`
	To              map[string]string `json:"to"`
}

type SweepRow struct {
	OffsetSeconds  int64   `json:"offsetSeconds"`
	Direction      string  `json:"direction"`
	Bucket         string  `json:"bucket"`
	Count          int64   `json:"count"`
	PluralCategory string  `json:"pluralCategory"`
	Text           *string `json:"text"`
	FallbackUsed   bool    `json:"fallbackUsed"`
}

type Sweep struct {
	Locale       string       `json:"locale"`
	PluralRuleID string       `json:"pluralRuleId"`
	Rows         []SweepRow   `json:"rows"`
	Events       []SweepEvent `json:"events"`
}

type Check struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type Summary struct {
	TotalCases     int `json:"totalCases"`
	OK             int `json:"ok"`
	WithFallback   int `json:"withFallback"`
	MissingData    int `json:"missingData"`
	InvalidRequest int `json:"invalidRequest"`
	TotalEvents    int `json:"totalEvents"`
	ChecksPassed   int `json:"checksPassed"`
	ChecksFailed   int `json:"checksFailed"`
}

type Report struct {
	SchemaVersion int      `json:"schemaVersion"`
	Contract      string   `json:"contract"`
	Tool          string   `json:"tool"`
	ReferenceTime string   `json:"referenceTime"`
	Timezone      string   `json:"timezone"`
	Cases         []Result `json:"cases"`
	Sweeps        []Sweep  `json:"sweeps"`
	Checks        []Check  `json:"checks"`
	Summary       Summary  `json:"summary"`
}

var headlineOffsets = []struct {
	kind   string
	offset int64
}{
	{"just_now", -7},
	{"minutes", -180},
	{"hours", -7200},
	{"date", -86400},
	{"future", 10800},
}

var sweepOffsets = []int64{
	-1814400, -950400, -432000, -259200, -172800, -86400, -86399,
	-75600, -39600, -18000, -10800, -7200, -3601, -3600, -3599,
	-1260, -660, -300, -180, -120, -61, -60, -59, -5, 0,
	5, 60, 120, 180, 300, 660, 1260, 3599, 3600, 3601,
	7200, 10800, 18000, 39600, 75600, 86399, 86400, 172800,
	259200, 432000, 950400, 1814400,
}

func Simulate(referenceValue, timezone string) (Report, error) {
	if timezone == "" {
		timezone = DefaultTZ
	}
	zone, err := time.LoadLocation(timezone)
	if err != nil {
		return Report{}, fmt.Errorf("unknown timezone %q", timezone)
	}
	ref, err := parseTime(referenceValue, zone)
	if err != nil {
		return Report{}, err
	}
	report := Report{
		SchemaVersion: SchemaVersion,
		Contract:      Contract,
		Tool:          "multilingual-relative-time-simulator (go)",
		ReferenceTime: ref.In(zone).Format(time.RFC3339),
		Timezone:      timezone,
	}
	for _, locale := range simLocales() {
		for _, scenario := range headlineOffsets {
			target := ref.Add(time.Duration(scenario.offset) * time.Second)
			result, _ := Evaluate(report.ReferenceTime, target.Format(time.RFC3339), timezone, []string{locale})
			if len(result.Results) == 1 {
				item := result.Results[0]
				item.CaseID = "headline/" + locale + "/" + scenario.kind
				item.ScenarioKind = scenario.kind
				report.Cases = append(report.Cases, item)
			}
		}
	}
	report.Sweeps = buildSweeps(report.ReferenceTime, timezone)
	for _, sweep := range report.Sweeps {
		for _, row := range sweep.Rows {
			target := ref.Add(time.Duration(row.OffsetSeconds) * time.Second).In(zone)
			response, _ := Evaluate(report.ReferenceTime, target.Format(time.RFC3339), timezone, []string{sweep.Locale})
			if len(response.Results) != 1 {
				continue
			}
			item := response.Results[0]
			item.CaseID = fmt.Sprintf("walk/%s/%d", sweep.Locale, row.OffsetSeconds)
			item.ScenarioKind = "boundary"
			report.Cases = append(report.Cases, item)
		}
	}
	report.Cases = append(report.Cases, buildDataGap(report.ReferenceTime, timezone))
	report.Checks = validate(report)
	report.Summary = summarize(report)
	return report, nil
}

func simLocales() []string {
	all := Locales()
	out := make([]string, 0, len(all))
	for _, locale := range all {
		if locale != "qq-QQ" {
			out = append(out, locale)
		}
	}
	sort.Strings(out)
	return out
}

func buildDataGap(reference, timezone string) Result {
	zone, _ := time.LoadLocation(timezone)
	ref, _ := time.Parse(time.RFC3339, reference)
	target := ref.Add(-180 * time.Second)
	response, _ := Evaluate(reference, target.In(zone).Format(time.RFC3339), timezone, []string{"qq-QQ"})
	item := response.Results[0]
	item.CaseID = "data-gap/qq-QQ/minutes"
	item.ScenarioKind = "data_gap"
	return item
}

func buildSweeps(reference, timezone string) []Sweep {
	zone, _ := time.LoadLocation(timezone)
	ref, _ := time.Parse(time.RFC3339, reference)
	sweeps := make([]Sweep, 0, len(simLocales()))
	for _, locale := range simLocales() {
		sweep := Sweep{Locale: locale}
		if pack, ok := localeRegistry[locale]; ok {
			sweep.PluralRuleID = pack.RuleID
		}
		var previous *Result
		for _, offset := range sweepOffsets {
			target := ref.Add(time.Duration(offset) * time.Second).In(zone)
			response, _ := Evaluate(reference, target.Format(time.RFC3339), timezone, []string{locale})
			if len(response.Results) == 0 {
				continue
			}
			current := response.Results[0]
			sweep.Rows = append(sweep.Rows, SweepRow{
				OffsetSeconds: offset, Direction: current.Direction, Bucket: current.Bucket,
				Count: current.Count, PluralCategory: current.PluralCategory,
				Text: current.Text, FallbackUsed: current.Fallback != nil && current.Fallback.Used,
			})
			if previous != nil {
				if previous.Bucket != current.Bucket {
					sweep.Events = append(sweep.Events, SweepEvent{
						Locale: locale, AtOffsetSeconds: offset, Kind: "bucket_change",
						From: map[string]string{"bucket": previous.Bucket, "count": fmt.Sprint(previous.Count)},
						To:   map[string]string{"bucket": current.Bucket, "count": fmt.Sprint(current.Count)},
					})
				}
				if previous.PluralCategory != current.PluralCategory && current.Bucket != "just" {
					sweep.Events = append(sweep.Events, SweepEvent{
						Locale: locale, AtOffsetSeconds: offset, Kind: "category_change",
						From: map[string]string{"count": fmt.Sprint(previous.Count), "pluralCategory": previous.PluralCategory},
						To:   map[string]string{"count": fmt.Sprint(current.Count), "pluralCategory": current.PluralCategory},
					})
				}
				if previous.Direction != current.Direction {
					sweep.Events = append(sweep.Events, SweepEvent{
						Locale: locale, AtOffsetSeconds: offset, Kind: "direction_change",
						From: map[string]string{"direction": previous.Direction},
						To:   map[string]string{"direction": current.Direction},
					})
				}
			}
			copy := current
			previous = &copy
		}
		sweeps = append(sweeps, sweep)
	}
	return sweeps
}
