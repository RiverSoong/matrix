package i18n

import (
	"strings"

	"github.com/riversoong/matrix/internal/settings"
)

// SettingKey is the key under which the selected UI language is persisted in
// the repository's settings table.
const SettingKey = settings.KeyLang

// ParseLang resolves a persisted language code. Unknown or empty values fall
// back to the default (Simplified Chinese).
func ParseLang(v string) Lang {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "en":
		return EN
	default:
		return ZH
	}
}

// Code returns the compact language code used by persisted settings and by the
// AI prompt's output-language rules. Add a case here when adding a language.
func (l Lang) Code() string {
	switch l {
	case EN:
		return "en"
	default:
		return "zh"
	}
}
