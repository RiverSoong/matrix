package ui

import (
	"strings"
	"testing"
)

func TestPaletteHelpers(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"#3D6FA8", "#3D6FA8"},
		{"3d6fa8", "#3D6FA8"},
		{" #abcdef ", "#ABCDEF"},
	} {
		c, err := parseHexColor(tc.in)
		if err != nil {
			t.Fatalf("parseHexColor(%q): %v", tc.in, err)
		}
		if got := formatHexColor(c); got != tc.want {
			t.Fatalf("formatHexColor(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{"", "#123", "#GGGGGG", "#1234567"} {
		if _, err := parseHexColor(bad); err == nil {
			t.Fatalf("parseHexColor(%q) should fail", bad)
		}
	}

	// All eight options must have distinct band sets, and every preset must
	// produce a full light/dark band and body set.
	seen := map[string]bool{}
	for _, p := range AllPalettes {
		if p == PaletteCustom {
			continue // custom colours come from settings, not a fixed palette
		}
		c := paletteColors(p)
		var bands []string
		for i := range c.Band {
			if formatHexColor(c.Body[i]) == formatHexColor(c.Band[i]) {
				t.Fatalf("palette %q quadrant %d body did not wash out", p, i+1)
			}
			if c.DarkBand[i].Red == 0 && c.DarkBand[i].Green == 0 && c.DarkBand[i].Blue == 0 {
				t.Fatalf("palette %q quadrant %d has empty dark band", p, i+1)
			}
			bands = append(bands, formatHexColor(c.Band[i]))
		}
		key := strings.Join(bands, ",")
		if seen[key] {
			t.Fatalf("duplicate palette bands for %q", p)
		}
		seen[key] = true
	}

	if text, _, _ := bandText(hexOrFallback("#E09689")); text.Red > 0.5 {
		t.Fatal("light band should use dark text")
	}
	if text, _, _ := bandText(hexOrFallback("#3D6FA8")); text.Red < 0.5 {
		t.Fatal("deep band should use light text")
	}
	if _, err := customPaletteColors([4]string{"#112233", "#445566", "#778899", "#AABBCC"}); err != nil {
		t.Fatalf("valid custom colours: %v", err)
	}
	if _, err := customPaletteColors([4]string{"#112233", "bad", "#778899", "#AABBCC"}); err == nil {
		t.Fatal("invalid custom colour should fail")
	}
	if got := formatHexColor(hexOrFallback("bad")); got != "#3D6FA8" {
		t.Fatalf("hexOrFallback(bad) = %q, want #3D6FA8", got)
	}
}
