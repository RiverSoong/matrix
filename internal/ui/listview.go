package ui

import (
	"time"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

// Column widths shared by the header and the rows so the dates line up.
const (
	listCheckWidth     = 40 // fits the checkbox's 40px hit area without overlapping the next column
	listTagsWidth      = 110
	listNotesWidth     = 180
	listAddedWidth     = 104
	listDueWidth       = 156
	listCompletedWidth = 104
)

// listRowItem is either a quadrant section header or one task row in the flat
// scrolling list: one virtualised list carries all four groups so they scroll
// together and never overflow the window.
type listRowItem struct {
	isHeader bool
	quadrant model.Quadrant
	count    int
	task     model.Task
}

// listRows groups the visible tasks by quadrant, sorting each group with the
// chosen key. Completed tasks either sink to the bottom of their group or are
// hidden altogether.
func (m *Model) listRows() []listRowItem {
	var rows []listRowItem
	for _, q := range model.Quadrants {
		var group []model.Task
		for _, t := range m.all {
			if t.Quadrant == q && (m.showCompleted || !t.Done) {
				group = append(group, t)
			}
		}
		group = m.sortTasks(group)
		rows = append(rows, listRowItem{isHeader: true, quadrant: q, count: len(group)})
		for _, t := range group {
			rows = append(rows, listRowItem{task: t})
		}
	}
	return rows
}

// listView renders all tasks grouped into four quadrant sections. The column
// headers double as sort buttons; the toolbar's checkbox controls whether
// completed tasks are shown.
func (m *Model) listView(c vivaui.C) {
	rows := m.listRows()
	pad, gap := float32(16), float32(8)
	if m.compactSpacing() {
		pad, gap = 8, 4
	}
	detailWidth := m.detailColumnWidth()
	vivaui.Column(c).Fill().Pad(pad).Gap(gap).Children(func() {
		vivaui.Row(c).Gap(8).Items(vivaui.Center).PadX(4).PadY(2).Children(func() {
			if m.hasField(FieldDone) {
				vivaui.Row(c).Width(listCheckWidth)
			}
			if m.hasField(FieldTags) {
				vivaui.Text(c, m.T(i18n.ListColTags)).Width(listTagsWidth).Bold().Muted()
			}
			m.listSortHeader(c, i18n.ListColTitle, 0, ListSortDefault, true)
			if m.hasField(FieldDetail) {
				vivaui.Text(c, m.T(i18n.ListColNotes)).Width(listNotesWidth + detailWidth).Bold().Muted()
			}
			// Narrow windows keep the actionable columns (tags, title, notes,
			// due) and drop the date bookkeeping columns from both header and
			// rows so nothing clips at the right edge.
			if m.hasField(FieldCreated) && !m.narrowRows {
				m.listSortHeader(c, i18n.ListColCreated, listAddedWidth, ListSortAdded, false)
			}
			if m.hasField(FieldDue) {
				m.listSortHeader(c, i18n.ListColDue, listDueWidth, ListSortDue, false)
			}
			if m.hasField(FieldCompleted) && !m.narrowRows {
				m.listSortHeader(c, i18n.ListColCompleted, listCompletedWidth, ListSortCompleted, false)
			}
		})
		vivaui.Divider(c)

		state := &m.list
		state.Key = func(i int) int {
			if rows[i].isHeader {
				return -int(rows[i].quadrant) - 1 // negative keys for quadrant bands
			}
			return int(rows[i].task.ID)
		}
		state.Label = func(i int) string {
			if rows[i].isHeader {
				return m.quadrantName(rows[i].quadrant)
			}
			return rows[i].task.Title
		}
		vivaui.List(c, state, len(rows), func(row vivaui.ListRow) {
			item := rows[row.Index]
			if item.isHeader {
				m.listGroupHeader(row.C, item.quadrant, item.count)
				return
			}
			m.listTaskRow(row, item.task)
		}).Label(m.T(i18n.ViewList)).Grow(1)
	})
}

// listSortHeader renders one column heading as a sort button. Clicking a new
// column sorts by it ascending; clicking the active column flips the direction.
func (m *Model) listSortHeader(c vivaui.C, key i18n.Key, width float32, sort ListSort, grow bool) {
	label := m.T(key)
	if m.listSort == sort {
		if m.listSortDesc {
			label += " ↓"
		} else {
			label += " ↑"
		}
	}
	col := vivaui.Row(c).Gap(4).Items(vivaui.Center).Hit(vivaui.ID(c), m.T(key))
	if grow {
		col.Grow(1)
	} else {
		col.Width(width)
	}
	col.Children(func() {
		vivaui.Text(c, label).Bold().Muted()
	})
	if col.Clicked() {
		c.After(func() {
			if m.listSort == sort {
				m.SetListSortDesc(!m.listSortDesc)
			} else {
				m.SetListSort(sort)
				m.SetListSortDesc(false)
			}
		})
	}
}

// listGroupHeader renders a quadrant's band in that quadrant's deep colour.
func (m *Model) listGroupHeader(c vivaui.C, q model.Quadrant, count int) {
	isDark := appearanceIsDark(c.Theme())
	white, soft, badge := m.quadrantBandText(q, isDark)
	padY, margin := float32(6), float32(4)
	if m.compactSpacing() {
		padY, margin = 4, 2
	}
	vivaui.Row(c).Fill().PadY(padY).PadX(10).Gap(8).Items(vivaui.Center).
		MarginBottom(margin).Radius(8).
		Background(m.quadrantDeep(q, isDark)).
		Children(func() {
			vivaui.Text(c, m.quadrantName(q)).Bold().Color(white)
			vivaui.Text(c, m.quadrantDesc(q)).Color(soft)
			vivaui.Spacer(c)
			vivaui.Text(c, countLabel(count)).Color(soft)
			m.quadrantCreateButton(c, q, badge, white)
		})
}

func (m *Model) listTaskRow(row vivaui.ListRow, t model.Task) {
	c := row.C
	rowPadY, _ := m.rowPadding()
	row.Element.Gap(8).Items(vivaui.Center).PadY(rowPadY).PadX(4)

	if m.hasField(FieldDone) {
		done := t.Done
		vivaui.Row(c).Width(listCheckWidth).Items(vivaui.Center).Children(func() {
			if vivaui.Checkbox(c, &done, "").Changed() {
				m.toggleDone(t.ID, done)
			}
		})
	}

	// An untagged task leaves the column blank so titles do not compete with
	// placeholder dashes; the fixed width keeps every title aligned.
	if m.hasField(FieldTags) {
		vivaui.Text(c, hashTags(t.Tags)).Width(listTagsWidth).Ellipsis().Muted()
	}

	title := vivaui.Text(c, t.Title).Ellipsis().Grow(1)
	if t.Done {
		title.Muted()
	}

	detailWidth := m.detailColumnWidth()
	if m.hasField(FieldDetail) {
		// One clickable cell covers both the notes excerpt and the "≡ 详情" chip,
		// so every row has a single detail entry and declares a single popover.
		open := m.detailToggle(t.ID)
		notes := vivaui.Row(c).Width(listNotesWidth+detailWidth).MinWidth(listNotesWidth+detailWidth).
			Gap(8).Items(vivaui.Center).
			Hit(vivaui.ID(c), m.T(i18n.DetailButton)).Children(func() {
			vivaui.Text(c, notesExcerpt(t.Notes)).Ellipsis().Muted().Grow(1)
			m.detailChipBadge(c, detailWidth)
		})
		if notes.Clicked() {
			*open = !*open
		}
		m.detailPopover(c, notes, t)
	} else {
		m.detailPopover(c, row.Element, t)
	}

	if m.hasField(FieldCreated) && !m.narrowRows {
		added := ""
		if !t.CreatedAt.IsZero() {
			added = t.CreatedAt.Format(dateLayout)
		}
		vivaui.Text(c, added).Width(listAddedWidth).Muted()
	}

	if m.hasField(FieldDue) {
		vivaui.Row(c).Width(listDueWidth).Items(vivaui.Center).Gap(6).Children(func() {
			if t.Due == nil {
				return
			}
			vivaui.Text(c, t.Due.Format(dateLayout))
			if !t.Done {
				if status := m.dueStatus(*t.Due); status != "" {
					vivaui.Text(c, status).Muted()
				}
			}
		})
	}

	if m.hasField(FieldCompleted) && !m.narrowRows {
		completed := ""
		if t.CompletedAt != nil {
			completed = t.CompletedAt.Format(dateLayout)
		}
		vivaui.Text(c, completed).Width(listCompletedWidth).Muted()
	}

	m.taskContextMenu(c, row.Element, t)
}

// dueStatus returns the urgency hint shown beside a full due date.
func (m *Model) dueStatus(d time.Time) string {
	today := time.Now()
	if d.Before(todayTruncate(today)) {
		return m.T(i18n.RowOverdue)
	}
	if sameDay(d, today) {
		return m.T(i18n.RowDueToday)
	}
	return ""
}
