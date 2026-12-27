package ui

import (
	"fmt"
	"github.com/riversoong/matrix/internal/settings"
	"strconv"
	"strings"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

// Palette identifies a named quadrant colour scheme, or user-defined colours.
type Palette string

const (
	PaletteDefault      Palette = "default"
	PaletteDeepBlue     Palette = "deep_blue"
	PaletteGraphite     Palette = "graphite"
	PaletteInkGreen     Palette = "ink_green"
	PaletteAmberBrown   Palette = "amber_brown"
	PalettePurpleNight  Palette = "purple_night"
	PaletteMorningWhite Palette = "morning_white"
	PaletteCustom       Palette = "custom"
)

// AllPalettes lists the selectable schemes in menu order.
var AllPalettes = []Palette{
	PaletteDefault, PaletteDeepBlue, PaletteGraphite, PaletteInkGreen,
	PaletteAmberBrown, PalettePurpleNight, PaletteMorningWhite, PaletteCustom,
}

// quadrantColors holds the title-band and body colour of each quadrant for both
// the light and dark appearances, indexed by q-1.
type quadrantColors struct {
	Band     [4]vivaui.Color
	DarkBand [4]vivaui.Color
	Body     [4]vivaui.Color
	DarkBody [4]vivaui.Color
}

// parseHexColor accepts #RRGGBB (case-insensitive, leading # optional).
func parseHexColor(s string) (vivaui.Color, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if len(s) != 6 {
		return vivaui.Color{}, fmt.Errorf("invalid colour %q", s)
	}
	n, err := strconv.ParseUint(s, 16, 24)
	if err != nil {
		return vivaui.Color{}, fmt.Errorf("invalid colour %q", s)
	}
	return vivaui.RGB(
		uint8(n>>16),
		uint8((n>>8)&0xff),
		uint8(n&0xff),
	), nil
}

func formatHexColor(c vivaui.Color) string {
	return fmt.Sprintf("#%02X%02X%02X",
		uint8(c.Red*255+0.5), uint8(c.Green*255+0.5), uint8(c.Blue*255+0.5))
}

func mixColor(a, b vivaui.Color, t float32) vivaui.Color {
	return vivaui.RGB(
		uint8((a.Red*(1-t)+b.Red*t)*255+0.5),
		uint8((a.Green*(1-t)+b.Green*t)*255+0.5),
		uint8((a.Blue*(1-t)+b.Blue*t)*255+0.5),
	)
}

var (
	whiteSurface    = vivaui.RGB(255, 255, 255)
	midnightSurface = vivaui.RGB(24, 28, 36)
)

// deriveColors expands four light-mode title-band colours into the full
// light/dark band and body sets. Bodies are the same hue washed out toward
// white (light) or toward midnight (dark); dark bands are slightly muted.
func deriveColors(base [4]vivaui.Color) quadrantColors {
	var c quadrantColors
	for i, b := range base {
		c.Band[i] = b
		c.DarkBand[i] = mixColor(b, midnightSurface, 0.10)
		c.Body[i] = mixColor(b, whiteSurface, 0.88)
		c.DarkBody[i] = mixColor(b, midnightSurface, 0.80)
	}
	return c
}

// defaultQuadrantColorHex backs hexOrFallback when a stored colour is corrupt.
const defaultQuadrantColorHex = "#3D6FA8"

// hexOrFallback parses a built-in palette constant or a stored custom colour.
// Invalid input yields a safe default rather than panicking at paint time.
func hexOrFallback(s string) vivaui.Color {
	c, err := parseHexColor(s)
	if err != nil {
		c, _ = parseHexColor(defaultQuadrantColorHex)
	}
	return c
}

// paletteColors returns the four quadrant colour sets for a named palette.
func paletteColors(p Palette) quadrantColors {
	switch p {
	case PaletteDeepBlue:
		return deriveColors([4]vivaui.Color{
			hexOrFallback("#3D6FA8"), hexOrFallback("#2E8585"), hexOrFallback("#C28A45"), hexOrFallback("#6A7F9E"),
		})
	case PaletteGraphite:
		return deriveColors([4]vivaui.Color{
			hexOrFallback("#A35E59"), hexOrFallback("#5C8278"), hexOrFallback("#A68A63"), hexOrFallback("#626C78"),
		})
	case PaletteInkGreen:
		return deriveColors([4]vivaui.Color{
			hexOrFallback("#AD6556"), hexOrFallback("#3E8A6B"), hexOrFallback("#A58A4A"), hexOrFallback("#6F857B"),
		})
	case PaletteAmberBrown:
		return deriveColors([4]vivaui.Color{
			hexOrFallback("#C06B4E"), hexOrFallback("#8E8B4E"), hexOrFallback("#BE8842"), hexOrFallback("#8C7664"),
		})
	case PalettePurpleNight:
		return deriveColors([4]vivaui.Color{
			hexOrFallback("#AE5D7E"), hexOrFallback("#6D6AAE"), hexOrFallback("#A78251"), hexOrFallback("#78708C"),
		})
	case PaletteMorningWhite:
		return deriveColors([4]vivaui.Color{
			hexOrFallback("#E09689"), hexOrFallback("#8CC39E"), hexOrFallback("#E9BA78"), hexOrFallback("#B6C2D1"),
		})
	default:
		// The original palette, kept verbatim so existing installations and
		// the app icon's semantic red/green/amber/slate hues stay unchanged.
		return quadrantColors{
			Band: [4]vivaui.Color{
				vivaui.RGB(222, 98, 88), vivaui.RGB(104, 168, 92),
				vivaui.RGB(224, 158, 62), vivaui.RGB(146, 156, 166),
			},
			DarkBand: [4]vivaui.Color{
				vivaui.RGB(198, 86, 78), vivaui.RGB(92, 152, 84),
				vivaui.RGB(202, 142, 58), vivaui.RGB(126, 136, 146),
			},
			Body: [4]vivaui.Color{
				vivaui.RGB(253, 236, 234), vivaui.RGB(237, 246, 234),
				vivaui.RGB(253, 243, 228), vivaui.RGB(240, 242, 245),
			},
			DarkBody: [4]vivaui.Color{
				vivaui.RGB(43, 30, 29), vivaui.RGB(28, 38, 27),
				vivaui.RGB(43, 34, 23), vivaui.RGB(32, 35, 39),
			},
		}
	}
}

// customPaletteColors derives the colour sets from four user-supplied hex bands.
func customPaletteColors(hex [4]string) (quadrantColors, error) {
	var base [4]vivaui.Color
	for i, s := range hex {
		c, err := parseHexColor(s)
		if err != nil {
			return quadrantColors{}, err
		}
		base[i] = c
	}
	return deriveColors(base), nil
}

// bandText returns the foreground colours to use on a title band, switching to
// dark ink when the band is light so custom and pastel presets stay readable.
func bandText(band vivaui.Color) (text, soft, badge vivaui.Color) {
	luma := (band.Red + band.Green + band.Blue) / 3
	if luma > 0.62 {
		ink := vivaui.RGB(28, 34, 46)
		return ink, vivaui.RGBA(28, 34, 46, 0.75), vivaui.RGBA(28, 34, 46, 0.10)
	}
	return vivaui.RGB(255, 255, 255),
		vivaui.RGBA(255, 255, 255, 0.85),
		vivaui.RGBA(255, 255, 255, 0.22)
}

func (m *Model) paletteKey(p Palette) i18n.Key {
	switch p {
	case PaletteDeepBlue:
		return i18n.PaletteDeepBlue
	case PaletteGraphite:
		return i18n.PaletteGraphite
	case PaletteInkGreen:
		return i18n.PaletteInkGreen
	case PaletteAmberBrown:
		return i18n.PaletteAmberBrown
	case PalettePurpleNight:
		return i18n.PalettePurpleNight
	case PaletteMorningWhite:
		return i18n.PaletteMorningWhite
	case PaletteCustom:
		return i18n.PaletteCustom
	default:
		return i18n.PaletteDefault
	}
}

func (m *Model) paletteLabel(p Palette) string {
	return m.T(m.paletteKey(p))
}

func parsePalette(v string) Palette {
	for _, p := range AllPalettes {
		if string(p) == v {
			return p
		}
	}
	return PaletteDefault
}

// colorDraft holds the four editable quadrant hex strings shown inline when
// the custom palette is selected in the Settings page.
type colorDraft struct {
	hex   [4]string
	error string
}

func (m *Model) syncColorDraft() {
	c := m.quadrantColorSet()
	for i := range m.colorEdit.hex {
		m.colorEdit.hex[i] = formatHexColor(c.Band[i])
	}
	m.colorEdit.error = ""
}

func (m *Model) customColorsValid() bool {
	for _, s := range m.customColorHex {
		if _, err := parseHexColor(s); err != nil {
			return false
		}
	}
	return true
}

func (m *Model) quadrantColorSet() quadrantColors {
	if m.palette == PaletteCustom && m.customColorsValid() {
		if c, err := customPaletteColors(m.customColorHex); err == nil {
			return c
		}
	}
	return paletteColors(m.palette)
}

func (m *Model) quadrantBand(q model.Quadrant, isDark bool) vivaui.Color {
	c := m.quadrantColorSet()
	i := int(q) - 1
	if isDark {
		return c.DarkBand[i]
	}
	return c.Band[i]
}

func (m *Model) quadrantSurface(q model.Quadrant, isDark bool) vivaui.Color {
	c := m.quadrantColorSet()
	i := int(q) - 1
	if isDark {
		return c.DarkBody[i]
	}
	return c.Body[i]
}

// loadCustomColors restores the four user-edited quadrant bands from the
// repository, falling back to the classic palette when absent or malformed.
func (m *Model) loadCustomColors() {
	def := paletteColors(PaletteDefault)
	for i := range m.customColorHex {
		m.customColorHex[i] = formatHexColor(def.Band[i])
	}
	if v, err := m.repo.Setting(settings.KeyQuadrantColors); err == nil {
		parts := strings.Split(v, ",")
		if len(parts) == 4 {
			var parsed [4]string
			for i, s := range parts {
				c, err := parseHexColor(s)
				if err != nil {
					return
				}
				parsed[i] = formatHexColor(c)
			}
			m.customColorHex = parsed
		}
	}
}

// Palette reports the active palette choice.
func (m *Model) Palette() Palette { return m.palette }

// CustomColorHex returns the four saved custom quadrant band colours.
func (m *Model) CustomColorHex() [4]string { return m.customColorHex }

// SetPalette persists and applies a named palette (or custom colours). When
// custom is picked for the first time, it starts from the currently displayed
// bands so the inline colour fields match what is on screen.
func (m *Model) SetPalette(p Palette) {
	if p == PaletteCustom {
		if v, err := m.repo.Setting(settings.KeyQuadrantColors); err != nil || v == "" {
			c := paletteColors(m.applied.palette)
			for i := range m.customColorHex {
				m.customColorHex[i] = formatHexColor(c.Band[i])
			}
			m.persistSetting(settings.KeyQuadrantColors, strings.Join(m.customColorHex[:], ","))
		}
	}
	m.palette = p
	m.applied.palette = p
	m.syncColorDraft()
	m.persistSetting(settings.KeyPalette, string(p))
}

// applyCustomColors validates the inline colour fields and saves them as soon
// as all four are valid. Invalid input leaves the last saved colours in place;
// showError reports the problem once the user presses Enter in a field.
func (m *Model) applyCustomColors(showError bool) {
	if m.palette != PaletteCustom {
		return
	}
	var parsed [4]string
	for i, s := range m.colorEdit.hex {
		c, err := parseHexColor(s)
		if err != nil {
			if showError {
				m.colorEdit.error = m.T(i18n.ColorInvalid)
			}
			return
		}
		parsed[i] = formatHexColor(c)
	}
	m.colorEdit.error = ""
	if parsed == m.customColorHex {
		return
	}
	m.customColorHex = parsed
	m.persistSetting(settings.KeyQuadrantColors, strings.Join(parsed[:], ","))
}
