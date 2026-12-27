package ui

import (
	"fmt"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

// palettePicker is the peer of the Theme row on the Settings page: presets are
// chosen directly from colour swatches, and Custom expands four inline hex
// fields just like the Custom layout option.
func (m *Model) palettePicker(c vivaui.C) {
	vivaui.Text(c, m.T(i18n.SettingsPalette)).Bold()
	// Four equal-width columns: fixed chip widths keep two- and three-character
	// labels aligned instead of Grow(1) distributing only leftover space.
	chipWidth := (c.Bounds().Width - 24) / 4
	for start := 0; start < len(AllPalettes); start += 4 {
		vivaui.Row(c).Fill().Gap(8).Children(func() {
			for _, p := range AllPalettes[start:min(start+4, len(AllPalettes))] {
				m.paletteChip(c, p, chipWidth)
			}
		})
	}
	vivaui.Text(c, m.T(i18n.PaletteHint)).Muted().MaxLines(2)
	if m.palette == PaletteCustom {
		vivaui.Text(c, m.T(i18n.SettingsQuadrantColors)).Bold()
		vivaui.Column(c).Gap(6).Children(func() {
			for i, q := range []model.Quadrant{model.Q1, model.Q2, model.Q3, model.Q4} {
				m.colorEditRow(c, q, i)
			}
		})
		if m.colorEdit.error != "" {
			vivaui.Text(c, m.colorEdit.error).Color(dangerTextColor()).MaxLines(2)
		}
	}
}

func (m *Model) paletteChip(c vivaui.C, p Palette, width float32) {
	colors := paletteColors(p)
	if p == PaletteCustom {
		colors = m.quadrantColorSet()
	}
	active := m.palette == p
	bg := c.Theme().Muted
	if active {
		bg = c.Theme().Primary.WithAlpha(0.14)
	}
	name := m.paletteLabel(p)
	if p == PaletteCustom {
		name = m.T(i18n.PaletteCustomChoice)
	}
	row := vivaui.Row(c).Width(width).Radius(10).Pad(8).Gap(8).Items(vivaui.Center).
		Background(bg).Hit(vivaui.ID(c), name)
	row.Children(func() {
		vivaui.Column(c).Gap(2).Children(func() {
			for k := 0; k < 2; k++ {
				vivaui.Row(c).Gap(2).Children(func() {
					for j := 0; j < 2; j++ {
						vivaui.Row(c).Width(12).Height(12).Radius(3).
							Background(colors.Band[k*2+j])
					}
				})
			}
		})
		vivaui.Text(c, m.paletteLabel(p)).Bold().Grow(1).Ellipsis()
	})
	if row.Clicked() {
		m.SetPalette(p)
	}
}

func (m *Model) colorEditRow(c vivaui.C, q model.Quadrant, i int) {
	hex := m.colorEdit.hex[i]
	swatch := hexOrFallback(hex)
	swatchText, _, _ := bandText(swatch)
	vivaui.Row(c).Fill().Gap(8).Items(vivaui.Center).Children(func() {
		vivaui.Row(c).Width(36).Height(28).Radius(7).
			Background(swatch).
			Children(func() {
				vivaui.Text(c, fmt.Sprintf("Q%d", q)).Bold().Color(swatchText).Center()
			})
		field := vivaui.TextField(c, &m.colorEdit.hex[i], m.quadrantName(q)+" · "+m.quadrantDesc(q), "#RRGGBB").Width(140)
		if field.Submitted() {
			m.applyCustomColors(true)
		}
		vivaui.Text(c, m.quadrantDesc(q)).Muted()
	})
}
