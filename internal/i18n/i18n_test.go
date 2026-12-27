package i18n

import "testing"

// TestAllLanguagesComplete catches a missing translation when a new Key or a
// new language is added: every language in All must define every Key with a
// non-empty string, and the maps must contain no extra keys.
func TestAllLanguagesComplete(t *testing.T) {
	count := len(zh)
	if count != len(en) {
		t.Fatalf("zh has %d keys, en has %d", count, len(en))
	}
	for i := 0; i < count; i++ {
		k := Key(i)
		for _, lang := range All {
			m, ok := table[lang]
			if !ok {
				t.Fatalf("language %d has no string table", lang)
			}
			if len(m) != count {
				t.Fatalf("language %d has %d keys, want %d", lang, len(m), count)
			}
			s, ok := m[k]
			if !ok || s == "" {
				t.Fatalf("language %d missing translation for key %d", lang, i)
			}
			if got := T(lang, k); got != s {
				t.Fatalf("T(%d, %d) = %q, want %q", lang, i, got, s)
			}
		}
	}
}

func TestParseLangAndCode(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  Lang
	}{
		{"", ZH},
		{"zh", ZH},
		{"ZH", ZH},
		{"en", EN},
		{" EN ", EN},
		{"fr", ZH},
	} {
		if got := ParseLang(tc.input); got != tc.want {
			t.Errorf("ParseLang(%q) = %d, want %d", tc.input, got, tc.want)
		}
	}
	if ZH.Code() != "zh" || EN.Code() != "en" {
		t.Fatalf("codes = %q, %q", ZH.Code(), EN.Code())
	}
	if ZH.String() != "中" || EN.String() != "En" || Lang(99).String() != "中" {
		t.Fatalf("labels = %q, %q, %q", ZH.String(), EN.String(), Lang(99).String())
	}
}

func TestTFallbacks(t *testing.T) {
	// An unsupported language falls back to English.
	if got, want := T(Lang(99), Q1Name), en[Q1Name]; got != want {
		t.Fatalf("T(unknown, Q1Name) = %q, want %q", got, want)
	}
	// An out-of-range key returns a visible placeholder instead of an empty string.
	if got := T(ZH, Key(len(zh)+1)); got != "?" {
		t.Fatalf("T(ZH, unknown key) = %q, want %q", got, "?")
	}
}
