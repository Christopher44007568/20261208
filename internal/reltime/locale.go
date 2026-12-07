package reltime

import (
	"fmt"
	"strings"
	"time"
)

type localePack struct {
	ID             string
	RuleID         string
	FallbackLocale string
	JustPast       string
	Now            string
	JustFuture     string
	Yesterday      string
	Tomorrow       string
	PastTemplate   string
	FutureTemplate string
	Units          map[string]map[string]string
	DateFormat     func(time.Time) string
}

func (p localePack) dateText(t time.Time) string {
	if p.DateFormat == nil {
		return t.Format("2006-01-02")
	}
	return p.DateFormat(t)
}

func (p localePack) unitWord(unit, category string) (string, bool) {
	forms, ok := p.Units[unit]
	if !ok {
		return "", false
	}
	word, ok := forms[category]
	return word, ok
}

var monthNames = map[string][]string{
	"en": {"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	"ru": {"января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"},
	"ar": {"يناير", "فبراير", "مارس", "أبريل", "مايو", "يونيو", "يوليو", "أغسطس", "سبتمبر", "أكتوبر", "نوفمبر", "ديسمبر"},
	"de": {"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"},
	"es": {"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"},
	"fr": {"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"},
}

func monthly(language string, format func(day int, month string, year int) string) func(time.Time) string {
	return func(t time.Time) string {
		return format(t.Day(), monthNames[language][int(t.Month())-1], t.Year())
	}
}

func forms(one, few, many, other string) map[string]string {
	return map[string]string{"one": one, "few": few, "many": many, "other": other}
}

func init() {
	registerLocale(localePack{
		ID: "zh-CN", RuleID: "zh",
		JustPast: "刚刚", Now: "现在", JustFuture: "即将",
		Yesterday: "昨天", Tomorrow: "明天",
		PastTemplate: "%d %s前", FutureTemplate: "%d %s后",
		Units: map[string]map[string]string{
			"minute": forms("分钟", "分钟", "分钟", "分钟"),
			"hour":   forms("小时", "小时", "小时", "小时"),
			"day":    forms("天", "天", "天", "天"),
		},
		DateFormat: func(t time.Time) string {
			return fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
		},
	})
	registerLocale(localePack{
		ID: "ja-JP", RuleID: "ja",
		JustPast: "たった今", Now: "現在", JustFuture: "まもなく",
		Yesterday: "昨日", Tomorrow: "明日",
		PastTemplate: "%d%s前", FutureTemplate: "%d%s後",
		Units: map[string]map[string]string{
			"minute": forms("分", "分", "分", "分"),
			"hour":   forms("時間", "時間", "時間", "時間"),
			"day":    forms("日", "日", "日", "日"),
		},
		DateFormat: func(t time.Time) string {
			return fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
		},
	})
	registerLocale(localePack{
		ID: "ko-KR", RuleID: "ko",
		JustPast: "방금", Now: "지금", JustFuture: "곧",
		Yesterday: "어제", Tomorrow: "내일",
		PastTemplate: "%d%s 전", FutureTemplate: "%d%s 후",
		Units: map[string]map[string]string{
			"minute": forms("분", "분", "분", "분"),
			"hour":   forms("시간", "시간", "시간", "시간"),
			"day":    forms("일", "일", "일", "일"),
		},
		DateFormat: func(t time.Time) string {
			return fmt.Sprintf("%d년 %d월 %d일", t.Year(), int(t.Month()), t.Day())
		},
	})
}

func renderText(p localePack, unit, direction string, count int64, category string) string {
	switch unit {
	case "second":
		switch direction {
		case "past":
			return p.JustPast
		case "future":
			return p.JustFuture
		default:
			return p.Now
		}
	case "day":
		if count == 1 {
			if direction == "past" {
				return p.Yesterday
			}
			if direction == "future" {
				return p.Tomorrow
			}
		}
	}
	word, ok := p.unitWord(unit, category)
	if !ok {
		return ""
	}
	template := p.PastTemplate
	if direction == "future" {
		template = p.FutureTemplate
	}
	return strings.ReplaceAll(fmt.Sprintf(template, count, word), "%%", "%")
}
