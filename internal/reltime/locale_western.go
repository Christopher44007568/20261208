package reltime

import "fmt"

func init() {
	registerLocale(localePack{
		ID: "en-US", RuleID: "en",
		JustPast: "just now", Now: "now", JustFuture: "in a moment",
		Yesterday: "Yesterday", Tomorrow: "Tomorrow",
		PastTemplate: "%d %s ago", FutureTemplate: "in %d %s",
		Units: map[string]map[string]string{
			"minute": forms("minute", "minutes", "minutes", "minutes"),
			"hour":   forms("hour", "hours", "hours", "hours"),
			"day":    forms("day", "days", "days", "days"),
		},
		DateFormat: monthly("en", func(day int, month string, year int) string {
			return fmt.Sprintf("%s %d, %d", month, day, year)
		}),
	})
	registerLocale(localePack{
		ID: "de-DE", RuleID: "de",
		JustPast: "gerade eben", Now: "jetzt", JustFuture: "gleich",
		Yesterday: "Gestern", Tomorrow: "Morgen",
		PastTemplate: "vor %d %s", FutureTemplate: "in %d %s",
		Units: map[string]map[string]string{
			"minute": forms("Minute", "Minuten", "Minuten", "Minuten"),
			"hour":   forms("Stunde", "Stunden", "Stunden", "Stunden"),
			"day":    forms("Tag", "Tage", "Tage", "Tage"),
		},
		DateFormat: monthly("de", func(day int, month string, year int) string {
			return fmt.Sprintf("%d. %s %d", day, month, year)
		}),
	})
	registerLocale(localePack{
		ID: "es-ES", RuleID: "es",
		JustPast: "ahora mismo", Now: "ahora", JustFuture: "en un momento",
		Yesterday: "Ayer", Tomorrow: "Mañana",
		PastTemplate: "hace %d %s", FutureTemplate: "dentro de %d %s",
		Units: map[string]map[string]string{
			"minute": forms("minuto", "minutos", "minutos", "minutos"),
			"hour":   forms("hora", "horas", "horas", "horas"),
			"day":    forms("día", "días", "días", "días"),
		},
		DateFormat: monthly("es", func(day int, month string, year int) string {
			return fmt.Sprintf("%d de %s de %d", day, month, year)
		}),
	})
	registerLocale(localePack{
		ID: "fr-FR", RuleID: "fr",
		JustPast: "à l'instant", Now: "maintenant", JustFuture: "dans un instant",
		Yesterday: "Hier", Tomorrow: "Demain",
		PastTemplate: "il y a %d %s", FutureTemplate: "dans %d %s",
		Units: map[string]map[string]string{
			"minute": forms("minute", "minutes", "minutes", "minutes"),
			"hour":   forms("heure", "heures", "heures", "heures"),
			"day":    forms("jour", "jours", "jours", "jours"),
		},
		DateFormat: monthly("fr", func(day int, month string, year int) string {
			return fmt.Sprintf("%d %s %d", day, month, year)
		}),
	})
}
