package ui

import (
	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/i18n"
	vivaui "github.com/vivaui/viva/ui"
)

// aiSettingsSection is the AI entry point on the dedicated settings page.
// All AI controls — enable switch, endpoint profiles, timeout, context and
// workload — live together on ViewAI to avoid duplicated settings.
func (m *Model) aiSettingsSection(c vivaui.C) {
	vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
		vivaui.Text(c, m.T(i18n.SettingsAI)).Bold().Grow(1)
		if vivaui.Button(c, m.T(i18n.AIOpenSettings)).Outline().Clicked() {
			m.view = ViewAI
		}
	})
}

// aiConfigDrawer manages AI endpoints as resources: a list on the left to
// select, activate, add or delete entries, and a form on the right to edit the
// selected one.
func (m *Model) aiConfigDrawer(c vivaui.C) {
	if vivaui.Drawer(c, &m.aiConfigOpen, m.T(i18n.AIProfile),
		vivaui.DrawerSpec{Side: vivaui.DrawerRight, Size: 640},
		func() { m.aiConfigBody(c) }, func() { m.aiConfigFooter(c) }) {
		m.aiConfigOpen = false
		m.aiStatus = ""
		m.syncAIDraft()
	}
}

func (m *Model) aiConfigBody(c vivaui.C) {
	vivaui.Row(c).Fill().Gap(12).Pad(12).Children(func() {
		// Resource list. The drawer title already names this area, so the
		// column goes straight to its contents.
		vivaui.Column(c).Width(230).Gap(8).Children(func() {
			if len(m.aiConfig.Profiles) == 0 {
				vivaui.Wrap(c, m.T(i18n.AIEmptyProfiles)).Muted().Grow(1)
			} else {
				vivaui.List(c, &m.aiList, len(m.aiConfig.Profiles), func(row vivaui.ListRow) {
					m.aiProfileRow(row.C, m.aiConfig.Profiles[row.Index])
				}).Grow(1)
			}
			vivaui.Row(c).Gap(6).Children(func() {
				if vivaui.Button(c, m.T(i18n.AIAddProfile)).Outline().Clicked() {
					m.aiAction = aiActionAdd
				}
				if len(m.aiConfig.Profiles) > 0 && vivaui.Button(c, m.T(i18n.AIDeleteProfile)).Ghost().Clicked() {
					m.aiAction = aiActionDelete
				}
			})
		})

		// Form for the selected resource; hidden while there is nothing to edit.
		if len(m.aiConfig.Profiles) == 0 {
			return
		}
		vivaui.Column(c).Fill().Gap(8).Children(func() {
			vivaui.Text(c, m.T(i18n.AIEditProfile)).Bold()
			vivaui.Text(c, m.T(i18n.AIPrivacyHint)).Muted().MaxLines(2)

			m.fieldLabel(c, i18n.AIPlaceholderName)
			vivaui.TextField(c, &m.aiDraft.Name, m.T(i18n.AIPlaceholderName), m.T(i18n.AIPlaceholderName))

			m.fieldLabel(c, i18n.AIPlaceholderBaseURL)
			vivaui.TextField(c, &m.aiDraft.BaseURL, m.T(i18n.AIPlaceholderBaseURL), m.T(i18n.AIPlaceholderBaseURL))

			m.fieldLabel(c, i18n.AIPlaceholderKey)
			vivaui.TextField(c, &m.aiDraft.APIKey, m.T(i18n.AIPlaceholderKey), m.T(i18n.AIPlaceholderKey)).Secure()

			m.fieldLabel(c, i18n.AIPlaceholderModel)
			vivaui.TextField(c, &m.aiDraft.Model, m.T(i18n.AIPlaceholderModel), m.T(i18n.AIPlaceholderModel))

			if vivaui.Button(c, m.T(i18n.AITest)).Outline().Clicked() {
				m.testAIConnection()
			}
			if m.aiStatus != "" {
				vivaui.Text(c, m.aiStatus).Muted()
			}
		})
	})
}

// aiProfileRow renders one resource in the list: name, active badge, endpoint
// and model, plus an Activate action for entries that are not yet active.
func (m *Model) aiProfileRow(c vivaui.C, p ai.Profile) {
	active := p.ID == m.aiConfig.ActiveID
	selected := p.ID == m.aiEditID
	bg := c.Theme().Muted
	if selected {
		bg = c.Theme().Primary.WithAlpha(0.12)
	}
	vivaui.Column(c).Fill().Radius(8).Pad(8).Gap(4).Background(bg).Children(func() {
		head := vivaui.Row(c).Fill().Gap(6).Items(vivaui.Center).Hit(vivaui.ID(c), p.Name)
		head.Children(func() {
			vivaui.Text(c, p.Name).Bold().Grow(1).Ellipsis()
			if active {
				vivaui.Text(c, m.T(i18n.AIActiveTag)).Color(c.Theme().Primary)
			}
		})
		if head.Clicked() {
			m.aiAction = aiActionSelect
			m.aiPendingID = p.ID
		}
		vivaui.Text(c, p.BaseURL).Muted().Ellipsis()
		vivaui.Text(c, p.Model).Muted().Ellipsis()
		if !active {
			if vivaui.Button(c, m.T(i18n.AIActivate)).Outline().Clicked() {
				m.aiAction = aiActionActivate
				m.aiPendingID = p.ID
			}
		}
	})
}

func (m *Model) aiConfigFooter(c vivaui.C) {
	vivaui.Row(c).Gap(8).Justify(vivaui.End).Children(func() {
		if vivaui.Button(c, m.T(i18n.EditorCancel)).Ghost().Clicked() {
			m.aiConfigOpen = false
			m.aiStatus = ""
			m.syncAIDraft()
		}
		if vivaui.Button(c, m.T(i18n.EditorSave)).Clicked() {
			m.aiAction = aiActionSave
			c.After(func() { m.aiConfigOpen = false })
		}
	})
}

// activeAIProfile returns the selected profile for suggestions.
func (m *Model) activeAIProfile() ai.Profile {
	return m.aiConfig.Active(m.aiConfig.ActiveID)
}
