package ui

import (
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

// trashView lists soft-deleted tasks so they can be restored with their tags or
// permanently removed one by one or all at once.
func (m *Model) trashView(c vivaui.C) {
	vivaui.Column(c).Fill().Pad(16).Gap(12).Children(func() {
		vivaui.Row(c).Gap(12).Items(vivaui.Baseline).Children(func() {
			vivaui.Text(c, m.T(i18n.ViewTrash)).FontSize(18).Bold()
			vivaui.Text(c, m.T(i18n.TrashHint)).Muted()
			vivaui.Spacer(c)
			if len(m.trash) > 0 && vivaui.Button(c, m.T(i18n.TrashEmptyButton)).DestructiveOutline().Clicked() {
				c.After(m.emptyTrash)
			}
		})
		vivaui.Divider(c)
		if len(m.trash) == 0 {
			vivaui.Text(c, m.T(i18n.TrashEmpty)).Muted()
			return
		}
		vivaui.List(c, &m.trashList, len(m.trash), func(row vivaui.ListRow) {
			m.trashRow(row, m.trash[row.Index])
		}).Grow(1)
	})
}

func (m *Model) trashRow(row vivaui.ListRow, t model.Task) {
	c := row.C
	chip := vivaui.RGBA(0, 0, 0, 0.03)
	if appearanceIsDark(c.Theme()) {
		chip = vivaui.RGBA(255, 255, 255, 0.06)
	}
	row.Element.Gap(8).Items(vivaui.Center).PadY(4).PadX(10).
		MarginBottom(4).Radius(8).Background(chip).
		Children(func() {
			vivaui.Text(c, t.Title).Ellipsis().Grow(1)
			vivaui.Text(c, m.quadrantName(t.Quadrant)).Width(120).Muted()
			deleted := ""
			if t.DeletedAt != nil {
				deleted = m.T(i18n.TrashDeleted) + " " + t.DeletedAt.Format(dateLayout)
			}
			vivaui.Text(c, deleted).Width(160).Muted()
			vivaui.Row(c).Width(200).Gap(8).Justify(vivaui.End).Children(func() {
				if vivaui.Button(c, m.T(i18n.TrashRestore)).Ghost().Clicked() {
					id := t.ID
					c.After(func() { m.restoreTask(id) })
				}
				if vivaui.Button(c, m.T(i18n.TrashPurge)).DestructiveOutline().Clicked() {
					id := t.ID
					c.After(func() { m.purgeTask(id) })
				}
			})
		})
}
