package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

// appearanceIsDark reports whether the theme is the dark one, judged by the
// luminance of the page background: the light theme's is near white, the dark
// theme's near black. The title-band and body palettes each pick their dark or
// light set from this, so the board follows the system appearance.
func appearanceIsDark(th *vivaui.Theme) bool {
	return (th.Background.Red+th.Background.Green+th.Background.Blue)/3 < 0.5
}

// quadrantDeep returns the active palette's title-band colour for q.
func (m *Model) quadrantDeep(q model.Quadrant, isDark bool) vivaui.Color {
	return m.quadrantBand(q, isDark)
}

// quadrantBody returns the active palette's soft task surface for q.
func (m *Model) quadrantBody(q model.Quadrant, isDark bool) vivaui.Color {
	return m.quadrantSurface(q, isDark)
}

// quadrantBandText returns readable foreground colours for a quadrant's title band.
func (m *Model) quadrantBandText(q model.Quadrant, isDark bool) (text, soft, badge vivaui.Color) {
	return bandText(m.quadrantBand(q, isDark))
}

// detailToggle returns the stable popover flag of one task.
func (m *Model) detailToggle(id int64) *bool {
	if m.detailOpen == nil {
		m.detailOpen = map[int64]*bool{}
	}
	open := m.detailOpen[id]
	if open == nil {
		open = new(bool)
		m.detailOpen[id] = open
	}
	return open
}

const (
	detailWidth      = 420
	detailLabelWidth = 72
	dateLayout       = "2006-01-02"
	shortDateLayout  = "06-01-02"
	// narrowWindowWidth is the window width below which secondary columns drop.
	narrowWindowWidth = 820
)

// dangerTextColor returns the shared warning/overdue colour.
func dangerTextColor() vivaui.Color { return vivaui.RGB(220, 82, 72) }

// quadrantCreateButton renders the "+" affordance shared by the board and list
// quadrant headers, opening the editor for q when clicked.
func (m *Model) quadrantCreateButton(c vivaui.C, q model.Quadrant, badge, fg vivaui.Color) {
	add := vivaui.Row(c).Radius(6).PadY(1).PadX(9).Background(badge).
		Hit(vivaui.ID(c), "+").Children(func() {
		vivaui.Text(c, "+").Bold().Color(fg)
	})
	if add.Clicked() {
		m.openEditor(q, nil)
	}
}

// detailPopover shows a task's full information hanging off anchor: quadrant,
// dates, tags, notes, plus quick edit and done actions. The card is a single
// two-column form: the task title shares the value column with every other
// field, so no separate "Task details" header is needed.
func (m *Model) detailPopover(c vivaui.C, anchor vivaui.Box, t model.Task) {
	open := m.detailToggle(t.ID)
	vivaui.PopoverWith(c, anchor, vivaui.PopoverSpec{
		Width: detailWidth,
		Align: vivaui.End,
	}, open, func() {
		// Compact spacing keeps the card short enough to open below a row in
		// the bottom quadrants without covering the quadrant title band.
		vivaui.Column(c).Gap(4).Children(func() {
			vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
				vivaui.Text(c, m.T(i18n.EditorFieldName)).Width(detailLabelWidth).Bold().Muted()
				vivaui.Text(c, t.Title).Bold().Grow(1)
			})

			vivaui.Divider(c)

			info := m.quadrantName(t.Quadrant)
			if desc := m.quadrantDesc(t.Quadrant); desc != "" {
				info += " · " + desc
			}
			m.detailRow(c, i18n.DetailQuadrant, info)

			due := ""
			if t.Due != nil {
				due = t.Due.Format(dateLayout)
				if !t.Done {
					if status := m.dueStatus(*t.Due); status != "" {
						due += " · " + status
					}
				}
			}
			m.detailRow(c, i18n.DetailDue, due)

			added := ""
			if !t.CreatedAt.IsZero() {
				added = t.CreatedAt.Format(dateLayout)
			}
			m.detailRow(c, i18n.DetailAdded, added)
			if t.CompletedAt != nil {
				m.detailRow(c, i18n.DetailCompleted, t.CompletedAt.Format(dateLayout))
			}
			m.detailRow(c, i18n.DetailTags, hashTags(t.Tags))

			vivaui.Divider(c)
			vivaui.Row(c).Gap(8).Items(vivaui.Start).Children(func() {
				vivaui.Text(c, m.T(i18n.EditorFieldNotes)).Width(detailLabelWidth).Bold().Muted()
				vivaui.Wrap(c, strings.TrimSpace(t.Notes)).Grow(1)
			})

			vivaui.Divider(c)
			vivaui.Row(c).Justify(vivaui.End).Gap(8).Children(func() {
				doneLabel := m.T(i18n.DetailMarkDone)
				if t.Done {
					doneLabel = m.T(i18n.DetailMarkUndone)
				}
				if vivaui.Button(c, doneLabel).Ghost().Clicked() {
					m.toggleDone(t.ID, !t.Done)
					*open = false
				}
				if vivaui.Button(c, m.T(i18n.EditorEditTitle)).Clicked() {
					task := t
					m.openEditor(task.Quadrant, &task)
					*open = false
				}
			})
		})
	})
}

// detailChipBackground returns the subtle surface behind a "≡ 详情" chip.
func detailChipBackground(th *vivaui.Theme) vivaui.Color {
	if appearanceIsDark(th) {
		return vivaui.RGBA(255, 255, 255, 0.10)
	}
	return vivaui.RGBA(255, 255, 255, 0.55)
}

// detailChipBadge renders the "≡ 详情" chip shared by the board and list rows.
func (m *Model) detailChipBadge(c vivaui.C, width float32) vivaui.Box {
	return vivaui.Row(c).Width(width).MinWidth(width).Radius(5).PadY(1).PadX(5).
		Background(detailChipBackground(c.Theme())).Children(func() {
		vivaui.Text(c, "≡ "+m.T(i18n.DetailButton)).Muted()
	})
}

// detailChip renders the "≡ 详情" button on a board row and declares the
// matching detail popover anchored to it.
func (m *Model) detailChip(c vivaui.C, t model.Task) vivaui.Box {
	btn := m.detailChipBadge(c, m.detailColumnWidth())
	btn.Hit(vivaui.ID(c), m.T(i18n.DetailButton))
	open := m.detailToggle(t.ID)
	if btn.Clicked() {
		*open = !*open
	}
	m.detailPopover(c, btn, t)
	return btn
}

func (m *Model) detailRow(c vivaui.C, key i18n.Key, value string) {
	vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
		vivaui.Text(c, m.T(key)).Width(detailLabelWidth).Bold().Muted()
		vivaui.Text(c, value).Grow(1)
	})
}

// notesExcerpt flattens a note to one line for compact previews.
func notesExcerpt(notes string) string {
	return strings.Join(strings.Fields(notes), " ")
}

// countLabel formats a task count.
func countLabel(n int) string { return strconv.Itoa(n) }

// boardDueStyle formats a due date compactly as YY-MM-DD and colours overdue
// and today's dates so the board keeps one fixed column width.
func (m *Model) boardDueStyle(d time.Time, th *vivaui.Theme) (string, vivaui.Color) {
	short := d.Format(shortDateLayout)
	today := time.Now()
	switch {
	case d.Before(todayTruncate(today)):
		return short, dangerTextColor()
	case sameDay(d, today):
		return short, vivaui.RGB(206, 138, 42)
	default:
		return short, th.MutedForeground
	}
}

// hashTags renders a task's tags as "#tag1 #tag2" for compact display.
func hashTags(tags []model.Tag) string {
	parts := make([]string, 0, len(tags))
	for _, tag := range tags {
		parts = append(parts, "#"+tag.Name)
	}
	return strings.Join(parts, " ")
}

func todayTruncate(t time.Time) time.Time {
	y, mo, d := t.Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, t.Location())
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}
