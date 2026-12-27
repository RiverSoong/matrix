package ui

import (
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	"github.com/vivaui/viva/gfx"
	vivaui "github.com/vivaui/viva/ui"
)

// boardMetrics holds the padding and gaps that relaxed and compact layouts use.
type boardMetrics struct {
	pad, gap                          float32
	radius, headerPadY, headerPadX    float32
	bodyPad                           float32
	rowPadY, rowPadX, rowGap, rowGapY float32
}

func (m *Model) boardMetrics() boardMetrics {
	b := boardMetrics{
		pad: 16, gap: 16, radius: 12, headerPadY: 10, headerPadX: 14,
		bodyPad: 12, rowPadX: 6, rowGap: 6,
	}
	if m.compactSpacing() {
		b = boardMetrics{
			pad: 8, gap: 8, radius: 9, headerPadY: 6, headerPadX: 10,
			bodyPad: 8, rowPadX: 4, rowGap: 4,
		}
	}
	b.rowPadY, b.rowGapY = m.rowPadding()
	return b
}

// board renders the 2x2 Eisenhower grid: four quadrant cards, each a drop target
// whose task rows are drag sources.
func (m *Model) board(c vivaui.C) {
	// Each row grows to half the available board height, so the cards never
	// stretch past their cell; the task list inside each card scrolls.
	bm := m.boardMetrics()
	vivaui.Column(c).Fill().Pad(bm.pad).Gap(bm.gap).Children(func() {
		// Top row: Q1 (do) and Q2 (schedule).
		vivaui.Row(c).Fill().Grow(1).Gap(bm.gap).Children(func() {
			m.quadrantCard(c, model.Q1, bm)
			m.quadrantCard(c, model.Q2, bm)
		})
		// Bottom row: Q3 (delegate) and Q4 (delete).
		vivaui.Row(c).Fill().Grow(1).Gap(bm.gap).Children(func() {
			m.quadrantCard(c, model.Q3, bm)
			m.quadrantCard(c, model.Q4, bm)
		})
	})
}

// quadrantCard renders one quadrant as a single soft colour family: a saturated
// title band on top and the tasks' pale body beneath it. The card is a drop
// target; each task row is a drag source.
func (m *Model) quadrantCard(c vivaui.C, q model.Quadrant, bm boardMetrics) {
	// Completed tasks leave the board once ticked off; they stay visible in the
	// list view, where they sink to the bottom with their completion date.
	total := len(m.tasks[q])
	tasks := make([]model.Task, 0, total)
	for _, t := range m.tasks[q] {
		if !t.Done {
			tasks = append(tasks, t)
		}
	}

	// The card identity names this quadrant as a drop target. The identity must
	// be captured before the children are declared so registerTarget and
	// DropTarget agree on the same id.
	//
	// The card's surface is the quadrant's pale body colour; the title band is a
	// child in the quadrant's deep colour, rounded to sit flush with the card's
	// top corners. A soft shadow lifts the card off the page and the palette
	// follows the system light/dark appearance.
	th := c.Theme()
	isDark := appearanceIsDark(th)
	id := vivaui.ID(c)
	card := vivaui.Column(c).Fill().Radius(bm.radius).
		Background(m.quadrantBody(q, isDark)).Shadow(gfx.ShadowSM).
		Hit(id, m.quadrantName(q)).
		DropTarget(&m.drag, m.canDrop, m.dropOn)
	m.registerTarget(id, q)
	cardScope := id.Scope()
	var scroll *vivaui.ScrollState // the list's scroll extent, read when painting the bar

	card.Children(func() {
		// Title band: the quadrant's deep colour with white text, a strategy
		// hint, the task count and a create button. The button opens the editor
		// with this quadrant already chosen, so a task can be added straight into
		// the quadrant without picking it in the drawer.
		white, soft, badge := m.quadrantBandText(q, isDark)
		vivaui.Row(c).Radius(bm.radius).PadY(bm.headerPadY).PadX(bm.headerPadX).Items(vivaui.Center).Gap(8).
			Background(m.quadrantDeep(q, isDark)).
			Children(func() {
				vivaui.Text(c, m.quadrantName(q)).Bold().Color(white)
				vivaui.Text(c, m.quadrantDesc(q)).Color(soft)
				vivaui.Spacer(c)
				vivaui.Text(c, countLabel(len(tasks))).Color(soft)
				m.quadrantCreateButton(c, q, badge, white)
			})

		// Body: the tasks on the card's pale surface, scrolling inside the card
		// when a quadrant is crowded.
		vivaui.Column(c).Fill().Pad(bm.bodyPad).Children(func() {
			if len(tasks) == 0 {
				// When every task in the quadrant is done, leave the body blank.
				// "暂无任务" only appears for a quadrant that has never had tasks.
				if total == 0 {
					vivaui.Row(c).Fill().Center().Children(func() {
						vivaui.Text(c, m.T(i18n.EmptyQuadrant)).Muted()
					})
				}
				return
			}
			state := &m.quadrantLists[int(q)]
			state.Key = func(i int) int { return int(tasks[i].ID) }
			state.Label = func(i int) string { return tasks[i].Title }
			area := vivaui.List(c, state, len(tasks), func(row vivaui.ListRow) {
				m.taskRow(row, tasks[row.Index], bm)
			}).Label(m.quadrantName(q)).Grow(1)
			scroll = area.ScrollState()

			// An overlay scrollbar on the right edge: painted only when the
			// content overflows and the pointer is inside this quadrant.
			vivaui.Column(c).Absolute().Right(6).Top(4).Bottom(4).Width(6).Radius(3).
				DrawOver(func(d *vivaui.DrawContext) {
					if scroll == nil || scroll.Max() <= 0 || m.tree == nil {
						return
					}
					if !m.tree.Within(d.Canvas.Hovered().Scope(), cardScope) {
						return
					}
					track := d.Rect
					d.Canvas.Rounded(track, 3, d.Fade(d.Theme.Muted))
					thumbH := max(24, track.Height*(track.Height/scroll.Content))
					thumb := gfx.Rect{
						X: track.X, Y: track.Y + (scroll.Offset/scroll.Max())*(track.Height-thumbH),
						Width: track.Width, Height: thumbH,
					}
					d.Canvas.Rounded(thumb, 3, d.Fade(d.Theme.Ring.WithAlpha(0.65)))
				})
		})
	})
}

// Fixed-width right-hand columns keep due dates and tags aligned even when a
// task has only some of them. The detail chip width follows the UI language.
const (
	boardTagsWidth = 92 // fixed prefix column, before the title
	boardDueWidth  = 68
)

// taskRow renders one task inside a quadrant: a done checkbox, a fixed-width
// tag prefix, the title, then aligned detail and due columns and a right-click
// context menu. The row is a drag source on a translucent white chip.
func (m *Model) taskRow(row vivaui.ListRow, t model.Task, bm boardMetrics) {
	c := row.C
	th := c.Theme()
	chip := vivaui.RGBA(255, 255, 255, 0.75)
	if appearanceIsDark(th) {
		chip = vivaui.RGBA(255, 255, 255, 0.06)
	}
	row.Element.Gap(bm.rowGap).Items(vivaui.Center).Radius(8).PadY(bm.rowPadY).PadX(bm.rowPadX).
		MarginBottom(bm.rowGapY).
		Background(chip).
		DragSource(&m.drag)
	m.registerSource(row.ID, t.ID)

	row.Element.Children(func() {
		// The checkbox writes done when the user toggles it; Changed reports the
		// write and the model persists it.
		if m.hasField(FieldDone) {
			vivaui.Row(c).Width(40).Items(vivaui.Center).Children(func() {
				done := t.Done
				if vivaui.Checkbox(c, &done, "").Changed() {
					m.toggleDone(t.ID, done)
				}
			})
		}

		// Tags lead the title in a fixed column so every title starts at the
		// same x, whether the task has one tag, several, or none. Narrow windows
		// drop this column first so the title still has room to be read.
		if m.hasField(FieldTags) && !m.narrowRows {
			vivaui.Row(c).Width(boardTagsWidth).Children(func() {
				if len(t.Tags) == 0 {
					return
				}
				vivaui.Text(c, hashTags(t.Tags)).Ellipsis().Muted()
			})
		}

		if m.inlineID == t.ID {
			m.inlineTitleField(c, t)
		} else {
			// The title has its own hit so a double click can start editing.
			// Register that identity as a drag source too: DragSource on the row
			// only receives presses that land on the row itself.
			titleID := vivaui.ID(c)
			m.registerSource(titleID, t.ID)
			title := vivaui.Text(c, t.Title).Ellipsis().Grow(1).
				Hit(titleID, t.Title).DragSource(&m.drag)
			if t.Done {
				// A completed task recedes: its title takes the muted text colour.
				title.Muted()
			}
			if title.DoubleClicked() {
				id, name := t.ID, t.Title
				c.After(func() { m.beginInlineTitle(id, name) })
			}
			m.taskContextMenu(c, title, t)
		}

		if m.hasField(FieldDetail) {
			vivaui.Row(c).Width(m.detailColumnWidth()).MinWidth(m.detailColumnWidth()).Children(func() {
				m.detailChip(c, t)
			})
		}

		if m.hasField(FieldDue) {
			vivaui.Row(c).Width(boardDueWidth).Children(func() {
				if t.Due == nil {
					return
				}
				label, color := m.boardDueStyle(*t.Due, th)
				vivaui.Text(c, label).Color(color)
			})
		}
	})

	// When the detail chip is hidden, anchor the popover on the row itself so
	// the context menu can still open the full task details.
	if !m.hasField(FieldDetail) {
		m.detailPopover(c, row.Element, t)
	}

	// Right-click shows the context menu on the row or directly on its title.
	m.taskContextMenu(c, row.Element, t)
}

func (m *Model) taskContextMenu(c vivaui.C, target vivaui.Box, t model.Task) {
	vivaui.ContextMenu(c, target, func(menu *vivaui.MenuItems) {
		if !m.hasField(FieldDetail) && menu.Item(m.T(i18n.DetailButton)).Clicked() {
			*m.detailToggle(t.ID) = true
		}
		if menu.Item(m.T(i18n.EditorEditTitle)).Clicked() {
			task := t
			m.openEditor(t.Quadrant, &task)
		}
		if menu.Item(m.T(i18n.EditorDelete)).Destructive().Clicked() {
			m.deleteTask(t.ID)
		}
	})
}

// inlineTitleField replaces a board task's title with an editable field in the
// same column, so the row's other columns stay put. Enter commits; once the
// field has taken focus, leaving it commits as well; Escape abandons the edit.
func (m *Model) inlineTitleField(c vivaui.C, t model.Task) {
	fieldID := vivaui.ID(c)
	field := vivaui.TextFieldID(c, fieldID, &m.inlineField,
		m.T(i18n.InlineTitleHit), m.T(i18n.EditorPlaceholderTitle)).Grow(1).DragSource(&m.drag)
	m.registerSource(fieldID, t.ID)
	focused := c.Canvas().Focused() == fieldID
	if focused {
		m.inlineFocused = true
	} else if m.inlineFocused {
		id := t.ID
		c.After(func() { m.commitInlineTitle(id) })
	}
	if !m.inlineFocused {
		c.Canvas().RequestFocus(fieldID)
	}
	if field.Submitted() {
		id := t.ID
		c.After(func() { m.commitInlineTitle(id) })
	}
	m.taskContextMenu(c, field, t)
}
