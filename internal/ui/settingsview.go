package ui

import (
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/update"
	vivaui "github.com/vivaui/viva/ui"
)

// settingsView is the dedicated settings page for infrequent choices: language,
// appearance, quadrant palettes, layout, AI and the local MCP interface.
func (m *Model) settingsView(c vivaui.C) {
	vivaui.Scroll(c).Fill().Children(func() {
		width := min(float32(760), c.Bounds().Width-40)
		vivaui.Row(c).Fill().Children(func() {
			vivaui.Spacer(c)
			vivaui.Column(c).Width(width).PadY(16).Gap(12).Children(func() {
				vivaui.Row(c).Gap(12).Items(vivaui.Baseline).Children(func() {
					vivaui.Text(c, m.T(i18n.ToolbarSettings)).FontSize(18).Bold()
					vivaui.Text(c, m.T(i18n.SettingsPageHint)).Muted().MaxLines(2)
				})
				vivaui.Divider(c)
				m.settingsSection(c, func() {
					vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
						vivaui.Text(c, m.T(i18n.SettingsLanguage)).Bold().Width(80)
						m.langSwitch(c)
					})
				})
				m.settingsSection(c, func() {
					vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
						vivaui.Text(c, m.T(i18n.SettingsTheme)).Bold().Width(80)
						vivaui.Choice(c, &m.themeMode, AllThemes, m.themeLabel)
					})
				})
				m.settingsSection(c, func() {
					m.palettePicker(c)
				})
				m.settingsSection(c, func() {
					vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
						vivaui.Text(c, m.T(i18n.SettingsLayout)).Bold().Width(80)
						vivaui.Choice(c, &m.layout, AllLayouts, m.layoutLabel)
					})
					if m.layout == LayoutCustom {
						vivaui.Text(c, m.T(i18n.SettingsFields)).Muted()
						vivaui.Column(c).Gap(6).Children(func() {
							for _, f := range AllTaskFields {
								if f == FieldDone {
									continue // mandatory in every layout, not a custom choice
								}
								field := f
								checked := m.customFields&fieldBit(field) != 0
								if vivaui.Checkbox(c, &checked, m.taskFieldLabel(field)).Changed() {
									m.setCustomField(field, checked)
								}
							}
						})
					}
				})
				m.settingsSection(c, func() { m.aiSettingsSection(c) })
				m.settingsSection(c, func() { m.mcpSettingsSection(c) })
				m.settingsSection(c, func() { m.updateSettingsSection(c) })
			})
			vivaui.Spacer(c)
		})
	})
}

func (m *Model) settingsSection(c vivaui.C, body func()) {
	vivaui.Column(c).FillWidth().Radius(12).Pad(14).Gap(8).
		Background(aiSectionBackground(c)).Children(body)
}

func (m *Model) updateSettingsSection(c vivaui.C) {
	vivaui.Text(c, m.T(i18n.SettingsUpdate)).Bold()
	vivaui.Text(c, m.T(i18n.SettingsUpdateHint)).Muted().MaxLines(2)

	vivaui.Switch(c, &m.autoCheck, m.T(i18n.SettingsUpdateCheckAuto))
	vivaui.Text(c, m.T(i18n.SettingsUpdateCheckAutoHint)).Muted()
	vivaui.Switch(c, &m.autoDownload, m.T(i18n.SettingsUpdateDownloadAuto))
	vivaui.Text(c, m.T(i18n.SettingsUpdateDownloadAutoHint)).Muted()
	vivaui.Switch(c, &m.autoInstall, m.T(i18n.SettingsUpdateInstallAuto))
	vivaui.Text(c, m.T(i18n.SettingsUpdateInstallAutoHint)).Muted()

	vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
		vivaui.Text(c, m.T(i18n.SettingsUpdateCurrent)+" "+update.CurrentVersion()).Muted()
		vivaui.Spacer(c)
		if vivaui.Button(c, m.T(i18n.SettingsUpdateCheck)).Outline().Clicked() {
			m.StartUpdateCheck(false)
		}
	})
}

func (m *Model) mcpSettingsSection(c vivaui.C) {
	vivaui.Text(c, m.T(i18n.SettingsMCP)).Bold()
	vivaui.Switch(c, &m.mcpEnabled, m.T(i18n.SettingsMCPAddress))
	if m.mcpEnabled {
		vivaui.Text(c, m.T(i18n.SettingsMCPOn))

		vivaui.Switch(c, &m.mcpLocalToken, m.T(i18n.SettingsMCPLocalToken))
		vivaui.Text(c, m.T(i18n.SettingsMCPLocalTokenHint)).Muted().MaxLines(2)

		vivaui.Switch(c, &m.mcpRemote, m.T(i18n.SettingsMCPRemote))
		vivaui.Text(c, m.T(i18n.SettingsMCPRemoteHint)).Muted()
		if m.mcpRemote {
			endpoints := m.MCPLANEndpoints()
			if len(endpoints) == 0 {
				vivaui.Text(c, m.T(i18n.SettingsMCPLANNone)).Muted()
			}
			for _, ep := range endpoints {
				vivaui.Text(c, ep.Interface+": "+m.T(i18n.SettingsMCPLANURL)+" "+ep.URL).Muted()
			}
		}
		if m.mcpRemote || m.mcpLocalToken {
			vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
				vivaui.Text(c, m.T(i18n.SettingsMCPToken)).Bold().Width(100)
				field := vivaui.TextField(c, &m.mcpTokenDraft, m.T(i18n.SettingsMCPToken), m.T(i18n.SettingsMCPToken)).Grow(1)
				if !m.mcpTokenVisible {
					field.Secure()
				}
				showLabel := m.T(i18n.SettingsMCPTokenShow)
				if m.mcpTokenVisible {
					showLabel = m.T(i18n.SettingsMCPTokenHide)
				}
				if vivaui.Button(c, showLabel).Outline().Clicked() {
					m.mcpTokenVisible = !m.mcpTokenVisible
				}
				if vivaui.Button(c, m.T(i18n.SettingsMCPRegenerate)).Outline().Clicked() {
					_ = m.RegenerateMCPToken()
				}
			})
		}
		if m.mcpError != "" {
			vivaui.Text(c, m.mcpError).Muted()
		}
		vivaui.Text(c, m.T(i18n.SettingsMCPHint)).Muted().MaxLines(2)
	}
	vivaui.Text(c, m.T(i18n.SettingsMCPCmdHint)).Muted()
}
