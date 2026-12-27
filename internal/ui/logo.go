package ui

import (
	"math"

	"github.com/vivaui/viva/gfx"
	vivaui "github.com/vivaui/viva/ui"
)

// viewIcon draws a 24x24 glyph for one top-level view, used by the icon-only
// tab bar in compact, minimal and custom layouts. The enclosing Box carries the
// view's accessible name, so existing labels and tests keep working.
func (m *Model) viewIcon(c vivaui.C, v View, active bool) vivaui.Box {
	box := vivaui.Row(c).Size(30, 28).Radius(6).Items(vivaui.Center).Justify(vivaui.Center).
		Background(c.Theme().Background.WithAlpha(0.55))
	if active {
		box.Background(c.Theme().Primary.WithAlpha(0.16))
	}
	return box.Draw(func(d *vivaui.DrawContext) {
		// Muted is the titlebar's own background in light mode, so inactive
		// glyphs need MutedForeground to stay visible against the strip.
		color := d.Theme.MutedForeground
		if active {
			color = d.Theme.Primary
		}
		p := d.Canvas.PathBuilder()
		switch v {
		case ViewBoard:
			for _, x := range []float32{4, 14} {
				for _, y := range []float32{4, 14} {
					p.MoveTo(x, y)
					p.LineTo(x+6, y)
					p.LineTo(x+6, y+6)
					p.LineTo(x, y+6)
					p.Close()
				}
			}
		case ViewList:
			p.MoveTo(4, 6)
			p.LineTo(20, 6)
			p.MoveTo(4, 12)
			p.LineTo(16, 12)
			p.MoveTo(4, 18)
			p.LineTo(20, 18)
		case ViewStats:
			p.MoveTo(3, 20)
			p.LineTo(21, 20)
			p.MoveTo(6, 20)
			p.LineTo(6, 14)
			p.MoveTo(12, 20)
			p.LineTo(12, 9)
			p.MoveTo(18, 20)
			p.LineTo(18, 5)
		case ViewTags:
			p.MoveTo(4, 11)
			p.LineTo(4, 4)
			p.LineTo(11, 4)
			p.LineTo(20, 13)
			p.LineTo(13, 20)
			p.Close()
		case ViewAI:
			// Four-point sparkle for the AI settings view.
			p.MoveTo(12, 3)
			p.LineTo(14.2, 9.8)
			p.LineTo(21, 12)
			p.LineTo(14.2, 14.2)
			p.LineTo(12, 21)
			p.LineTo(9.8, 14.2)
			p.LineTo(3, 12)
			p.LineTo(9.8, 9.8)
			p.Close()
		case ViewTrash:
			p.MoveTo(4, 7)
			p.LineTo(20, 7)
			p.MoveTo(9, 7)
			p.LineTo(9, 4)
			p.LineTo(15, 4)
			p.LineTo(15, 7)
			p.MoveTo(6, 7)
			p.LineTo(7, 20)
			p.LineTo(17, 20)
			p.LineTo(18, 7)
			p.MoveTo(10, 11)
			p.LineTo(10, 16)
			p.MoveTo(14, 11)
			p.LineTo(14, 16)
		case ViewSettings:
			// Eight-tooth gear with a punched-out centre hole.
			const teeth = 8
			for i := 0; i < teeth*4; i++ {
				angle := 2*math.Pi*float32(i)/float32(teeth*4) - math.Pi/2
				radius := float32(8)
				if i%4 == 1 || i%4 == 2 {
					radius = 10.5
				}
				x := 12 + radius*float32(math.Cos(float64(angle)))
				y := 12 + radius*float32(math.Sin(float64(angle)))
				if i == 0 {
					p.MoveTo(x, y)
				} else {
					p.LineTo(x, y)
				}
			}
			p.Close()
			for i := 0; i < 16; i++ {
				angle := 2 * math.Pi * float32(i) / 16
				x := 12 + 3.3*float32(math.Cos(float64(angle)))
				y := 12 + 3.3*float32(math.Sin(float64(angle)))
				if i == 0 {
					p.MoveTo(x, y)
				} else {
					p.LineTo(x, y)
				}
			}
			p.Close()
		}
		side := min(d.Rect.Width, d.Rect.Height) * 0.76
		icon := gfx.Rect{
			X:     d.Rect.X + (d.Rect.Width-side)/2,
			Y:     d.Rect.Y + (d.Rect.Height-side)/2,
			Width: side, Height: side,
		}
		style := gfx.PathStyle{
			Stroke:      d.Fade(color),
			StrokeWidth: 2,
			Cap:         gfx.CapRound,
			Join:        gfx.JoinRound,
		}
		if v == ViewSettings {
			style.Fill = d.Fade(color.WithAlpha(0.12))
			style.FillRule = gfx.PathFillEvenOdd
			style.StrokeWidth = 1.5
		}
		d.Canvas.DrawPath(p.Path(24, 24), icon, style)
	})
}
