package ui

import (
	"strconv"
	"time"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

const (
	statsMaxWidth = 760
	statsGap      = 12
	statsCardPad  = 14
)

// stats renders a scrollable, card-based overview: headline counts, completion
// rate, per-quadrant distribution and the last seven days of completions.
func (m *Model) stats(c vivaui.C) {
	total := len(m.all)
	done := 0
	overdue := 0
	today := time.Now()
	dayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	for _, t := range m.all {
		if t.Done {
			done++
		} else if t.Due != nil && t.Due.Before(dayStart) {
			overdue++
		}
	}
	rate := 0.0
	if total > 0 {
		rate = float64(done) / float64(total)
	}

	vivaui.Scroll(c).Fill().Children(func() {
		width := min(float32(statsMaxWidth), c.Bounds().Width-40)
		contentWidth := width - 2*statsCardPad
		cardWidth := (contentWidth - 3*statsGap) / 4
		barWidth := (contentWidth - 6*8) / 7

		vivaui.Row(c).Fill().Children(func() {
			vivaui.Spacer(c)
			vivaui.Column(c).Width(width).PadY(16).Gap(statsGap).Children(func() {
				vivaui.Row(c).Gap(statsGap).Items(vivaui.Baseline).Children(func() {
					vivaui.Text(c, m.T(i18n.ViewStats)).FontSize(18).Bold()
					vivaui.Text(c, m.T(i18n.StatsPageHint)).Muted().MaxLines(2)
				})
				vivaui.Divider(c)

				// Headline numbers, including overdue tasks that need attention.
				vivaui.Row(c).Gap(statsGap).Children(func() {
					m.statCard(c, cardWidth, m.T(i18n.StatsTotal), total)
					m.statCard(c, cardWidth, m.T(i18n.StatsDone), done)
					m.statCard(c, cardWidth, m.T(i18n.StatsPending), total-done)
					m.statCard(c, cardWidth, m.T(i18n.RowOverdue), overdue)
				})

				// Overall completion rate.
				m.statsSection(c, func() {
					vivaui.Row(c).Gap(8).Items(vivaui.Baseline).Children(func() {
						vivaui.Text(c, m.T(i18n.StatsCompletion)).Bold().Grow(1)
						vivaui.Text(c, strconv.Itoa(int(rate*100))+"%").FontSize(18).Bold()
					})
					m.progressBar(c, rate, c.Theme().Primary, false)
				})

				// Per-quadrant distribution, one coloured bar each.
				m.statsSection(c, func() {
					vivaui.Text(c, m.T(i18n.StatsByQuadrant)).Bold()
					isDark := appearanceIsDark(c.Theme())
					for _, q := range model.Quadrants {
						q := q
						count := 0
						for _, t := range m.all {
							if t.Quadrant == q {
								count++
							}
						}
						share := 0.0
						if total > 0 {
							share = float64(count) / float64(total)
						}
						vivaui.Row(c).Gap(10).Items(vivaui.Center).Children(func() {
							// English quadrant names reach "Not Urgent, Not Important".
							vivaui.Text(c, m.quadrantName(q)).Muted().Width(200)
							m.progressBar(c, share, m.quadrantDeep(q, isDark), true)
							vivaui.Text(c, strconv.Itoa(count)).Muted().Width(36)
						})
					}
				})

				// Seven-day completion trend.
				labels, counts := m.dailyCompletions(today)
				maxCount := 1
				for _, n := range counts {
					if n > maxCount {
						maxCount = n
					}
				}
				m.statsSection(c, func() {
					vivaui.Row(c).Gap(8).Items(vivaui.Baseline).Children(func() {
						vivaui.Text(c, m.T(i18n.StatsLast7Days)).Bold().Grow(1)
						vivaui.Text(c, m.T(i18n.StatsCompletedLast7)+": "+strconv.Itoa(m.completedSince(today))).Muted()
					})
					vivaui.Row(c).Gap(8).Children(func() {
						for i, n := range counts {
							i, n := i, n
							vivaui.Column(c).Width(barWidth).Gap(6).Children(func() {
								// Fixed-height plot area anchors all bars to the same
								// baseline while their heights show the daily count.
								vivaui.Row(c).FillWidth().Height(48).Items(vivaui.End).Children(func() {
									h := 4 + float32(n)/float32(maxCount)*44
									vivaui.Row(c).FillWidth().Height(h).Radius(4).DrawOver(func(d *vivaui.DrawContext) {
										fill := d.Theme.Border
										if n > 0 || i == len(counts)-1 {
											fill = d.Fade(d.Theme.Primary)
										}
										d.Canvas.Rounded(d.Rect, 4, fill)
									})
								})
								vivaui.Row(c).FillWidth().Justify(vivaui.Center).Children(func() {
									vivaui.Text(c, labels[i]).Muted()
								})
							})
						}
					})
				})
			})
			vivaui.Spacer(c)
		})
	})
}

// statsSection renders one bordered/tinted card, matching the settings view.
func (m *Model) statsSection(c vivaui.C, body func()) {
	vivaui.Column(c).FillWidth().Radius(12).Pad(statsCardPad).Gap(10).
		Background(aiSectionBackground(c)).Children(body)
}

// statCard renders one headline number in a card of fixed equal width.
func (m *Model) statCard(c vivaui.C, width float32, label string, n int) {
	vivaui.Column(c).Width(width).Radius(12).Pad(statsCardPad).Gap(4).
		Background(aiSectionBackground(c)).Children(func() {
		vivaui.Text(c, strconv.Itoa(n)).FontSize(24).Bold()
		vivaui.Text(c, label).Muted()
	})
}

// progressBar draws a themed bar; grow=true lets it take leftover row width.
func (m *Model) progressBar(c vivaui.C, rate float64, fill vivaui.Color, grow bool) {
	rate = min(1, max(0, rate))
	bar := vivaui.Row(c).Height(8).Radius(4)
	if grow {
		bar = bar.Grow(1)
	} else {
		bar = bar.FillWidth()
	}
	bar.DrawOver(func(d *vivaui.DrawContext) {
		track := d.Rect
		d.Canvas.Rounded(track, 4, d.Theme.Border)
		if w := float32(rate) * track.Width; w > 0 {
			d.Canvas.Rounded(vivaui.Rect{X: track.X, Y: track.Y, Width: w, Height: track.Height},
				4, d.Fade(fill))
		}
	})
}

// dailyCompletions returns day-of-month labels and completed-task counts for
// the last seven calendar days, oldest first.
func (m *Model) dailyCompletions(now time.Time) ([]string, []int) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	labels := make([]string, 7)
	counts := make([]int, 7)
	for i := range counts {
		day := start.AddDate(0, 0, i-6)
		next := day.AddDate(0, 0, 1)
		labels[i] = strconv.Itoa(day.Day())
		for _, t := range m.all {
			if t.CompletedAt != nil && !t.CompletedAt.Before(day) && t.CompletedAt.Before(next) {
				counts[i]++
			}
		}
	}
	return labels, counts
}

// completedSince counts tasks completed during the last seven calendar days.
func (m *Model) completedSince(now time.Time) int {
	_, counts := m.dailyCompletions(now)
	total := 0
	for _, n := range counts {
		total += n
	}
	return total
}
