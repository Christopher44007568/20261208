package reltime

import "fmt"

func init() {
	registerLocale(localePack{
		ID: "ru-RU", RuleID: "ru",
		JustPast: "только что", Now: "сейчас", JustFuture: "через мгновение",
		Yesterday: "вчера", Tomorrow: "завтра",
		PastTemplate: "%d %s назад", FutureTemplate: "через %d %s",
		Units: map[string]map[string]string{
			"minute": forms("минута", "минуты", "минут", "минуты"),
			"hour":   forms("час", "часа", "часов", "часа"),
			"day":    forms("день", "дня", "дней", "дня"),
		},
		DateFormat: monthly("ru", func(day int, month string, year int) string {
			return fmt.Sprintf("%d %s %d", day, month, year)
		}),
	})
	registerLocale(localePack{
		ID: "ar-SA", RuleID: "ar",
		JustPast: "قبل قليل", Now: "الآن", JustFuture: "بعد قليل",
		Yesterday: "أمس", Tomorrow: "غدًا",
		PastTemplate: "قبل %d %s", FutureTemplate: "بعد %d %s",
		Units: map[string]map[string]string{
			"minute": {
				"zero": "دقائق", "one": "دقيقة", "two": "دقيقتان",
				"few": "دقائق", "many": "دقيقة", "other": "دقيقة",
			},
			"hour": {
				"zero": "ساعات", "one": "ساعة", "two": "ساعتان",
				"few": "ساعات", "many": "ساعة", "other": "ساعة",
			},
			"day": {
				"zero": "أيام", "one": "يوم", "two": "يومان",
				"few": "أيام", "many": "يوم", "other": "يوم",
			},
		},
		DateFormat: monthly("ar", func(day int, month string, year int) string {
			return fmt.Sprintf("%d %s %d", day, month, year)
		}),
	})
}
