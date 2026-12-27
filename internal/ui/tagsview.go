package ui

import (
	"strconv"
	"strings"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

// tagsView maintains the tag vocabulary: every tag is listed with the number of
// tasks carrying it and can be renamed or deleted. Deleting a tag only removes
// its links and can be undone from the toast.
func (m *Model) tagsView(c vivaui.C) {
	vivaui.Column(c).Fill().Pad(16).Gap(12).Children(func() {
		vivaui.Row(c).Gap(12).Items(vivaui.Baseline).Children(func() {
			vivaui.Text(c, m.T(i18n.ViewTags)).FontSize(18).Bold()
			vivaui.Text(c, m.T(i18n.TagsHint)).Muted()
		})
		vivaui.Divider(c)
		vivaui.Row(c).Gap(8).PadX(10).Items(vivaui.Center).Children(func() {
			vivaui.Text(c, "#"+m.T(i18n.ViewTags)).Bold().Muted().Grow(1)
			vivaui.Text(c, m.T(i18n.TagsCount)).Bold().Muted().Width(110)
			vivaui.Row(c).Width(280).Justify(vivaui.End).Children(func() {
				vivaui.Text(c, m.T(i18n.TagsActions)).Bold().Muted()
			})
		})
		if len(m.tagCounts) == 0 {
			vivaui.Text(c, m.T(i18n.TagsEmpty)).Muted()
			return
		}
		vivaui.List(c, &m.tagList, len(m.tagCounts), func(row vivaui.ListRow) {
			m.tagRow(row, m.tagCounts[row.Index])
		}).Grow(1)
	})
}

func (m *Model) tagRow(row vivaui.ListRow, tc model.TagCount) {
	c := row.C
	chip := vivaui.RGBA(0, 0, 0, 0.03)
	if appearanceIsDark(c.Theme()) {
		chip = vivaui.RGBA(255, 255, 255, 0.06)
	}
	editing := m.tagEditID == tc.ID
	row.Element.Radius(8).PadY(4).PadX(10).MarginBottom(4).Background(chip).
		Children(func() {
			vivaui.Column(c).FillWidth().Gap(4).Children(func() {
				vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
					vivaui.Text(c, "#"+tc.Name).Bold().Grow(1)
					vivaui.Text(c, strconv.Itoa(tc.Count)).
						Width(110).Muted()

					vivaui.Row(c).Width(280).Gap(8).Justify(vivaui.End).Children(func() {
						if editing {
							fieldID := vivaui.ID(c)
							field := vivaui.TextFieldID(c, fieldID, &m.tagEditField,
								m.T(i18n.TagsNewNamePlaceholder), m.T(i18n.TagsNewNamePlaceholder)).Width(130)
							c.Canvas().RequestFocus(fieldID)
							if field.Submitted() {
								id := tc.ID
								c.After(func() { m.saveTagRename(id) })
							}
							if vivaui.Button(c, m.T(i18n.EditorSave)).Clicked() {
								id := tc.ID
								c.After(func() { m.saveTagRename(id) })
							}
							if vivaui.Button(c, m.T(i18n.EditorCancel)).Ghost().Clicked() {
								c.After(m.cancelTagRename)
							}
							return
						}
						if vivaui.Button(c, m.T(i18n.TagsRename)).Ghost().Clicked() {
							id, name := tc.ID, tc.Name
							c.After(func() { m.beginTagRename(id, name) })
						}
						if vivaui.Button(c, m.T(i18n.EditorDelete)).DestructiveOutline().Clicked() {
							name := tc.Name
							c.After(func() { m.deleteTag(name) })
						}
					})
				})
				if editing {
					target := strings.TrimSpace(m.tagEditField.Text())
					if target != "" && target != tc.Name && containsName(m.tagNames(), target) {
						vivaui.Text(c, m.T(i18n.TagsMergeHint)).Muted()
					}
					if m.tagEditError != "" {
						vivaui.Text(c, m.tagEditError).Color(dangerTextColor())
					}
				}
			})
		})
}
