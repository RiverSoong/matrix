package i18n

// table indexes each language's string map. Add a new language's map here and
// to All / String / Code when introducing another UI language.
var table = map[Lang]map[Key]string{
	ZH: zh,
	EN: en,
}

// T returns the translation of k in lang, falling back to English and finally
// to a placeholder so the UI never shows an empty string.
func T(lang Lang, k Key) string {
	if m, ok := table[lang]; ok {
		if s, ok := m[k]; ok {
			return s
		}
	}
	if s, ok := table[EN][k]; ok {
		return s
	}
	return "?"
}
