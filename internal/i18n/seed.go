package i18n

const DefaultLocale = "en"

// SeedCatalog intentionally covers every fallback scenario:
//   - greeting: regional -> base -> default all non-empty (regional wins).
//   - login.button: regional empty string, base non-empty (empty skipped).
//   - logout: regional missing, base empty string, default non-empty.
//   - settings.title: regional and base missing, default non-empty.
//   - legacy.hint: defined as empty string everywhere -> unresolved.
//   - regional.only: only the regional variant defines it.
//   - base.only: only the base language defines it.
func SeedCatalog() Catalog {
	return Catalog{
		"zh-CN": {
			"greeting":      "你好（简体）",
			"login.button":  "",
			"regional.only": "仅地区变体存在",
			"legacy.hint":   "",
		},
		"zh": {
			"greeting":     "你好",
			"login.button": "登入",
			"logout":       "",
			"base.only":    "仅基础语言存在",
			"legacy.hint":  "",
		},
		"en": {
			"greeting":       "Hello",
			"login.button":   "Sign in",
			"logout":         "Sign out",
			"settings.title": "Settings",
			"legacy.hint":    "",
		},
	}
}
