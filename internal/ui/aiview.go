package ui

import (
	"strconv"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/i18n"
	vivaui "github.com/vivaui/viva/ui"
)

// The AI settings page has four scrollable sections: endpoint resources,
// personal/team context, live @owner workload and the scoring anchors.

func aiSectionBackground(c vivaui.C) vivaui.Color {
	if appearanceIsDark(c.Theme()) {
		return vivaui.RGBA(255, 255, 255, 0.05)
	}
	return vivaui.RGBA(0, 0, 0, 0.025)
}

func (m *Model) aiView(c vivaui.C) {
	vivaui.Column(c).Fill().Pad(16).Gap(12).Children(func() {
		vivaui.Row(c).Gap(12).Items(vivaui.Baseline).Children(func() {
			vivaui.Text(c, m.T(i18n.ViewAI)).FontSize(18).Bold()
			vivaui.Text(c, m.T(i18n.AISettingsHint)).Muted().MaxLines(2)
		})
		vivaui.Divider(c)
		vivaui.Scroll(c).Fill().Children(func() {
			vivaui.Column(c).FillWidth().Children(func() {
				m.aiEndpointsSection(c)
				m.aiContextSection(c)
				m.aiWorkloadSection(c)
				m.aiRubricSection(c)
			})
		})
	})
}

func (m *Model) aiEndpointsSection(c vivaui.C) {
	vivaui.Column(c).FillWidth().Radius(10).Pad(10).Gap(6).MarginBottom(8).
		Background(aiSectionBackground(c)).Children(func() {
		vivaui.Row(c).Gap(10).Items(vivaui.Center).Children(func() {
			vivaui.Text(c, m.T(i18n.AISectionEndpoints)).Bold().Grow(1)
			enabled := m.aiConfig.Enabled
			if vivaui.Switch(c, &enabled, m.T(i18n.AIEnable)).Changed() {
				m.setAIEnabled(enabled)
			}
			if vivaui.Button(c, m.T(i18n.AIProfile)).Outline().Clicked() {
				m.aiConfigOpen = true
			}
		})
		vivaui.Text(c, m.T(i18n.AIPrivacyHint)).Muted().MaxLines(2)
		active := m.activeAIProfile()
		status := m.T(i18n.AINoProfile)
		if active.ID != "" {
			status = active.Name + " · " + active.BaseURL + " · " + active.Model
		}
		vivaui.Text(c, status).Muted().Ellipsis()
		vivaui.Text(c, m.T(i18n.AITimeoutHint)).Muted().MaxLines(2)
		vivaui.Row(c).Gap(8).Items(vivaui.Center).Children(func() {
			field := vivaui.TextField(c, &m.aiTimeoutText, m.T(i18n.AITimeout), "120").Width(96)
			if field.Submitted() || vivaui.Button(c, m.T(i18n.AITimeoutSave)).Outline().Clicked() {
				m.saveAITimeout()
			}
		})
		if m.aiTimeoutError != "" {
			vivaui.Text(c, m.aiTimeoutError).Color(dangerTextColor())
		}
	})
}

func (m *Model) aiContextSection(c vivaui.C) {
	vivaui.Column(c).FillWidth().Radius(10).Pad(10).Gap(6).MarginBottom(8).
		Background(aiSectionBackground(c)).Children(func() {
		vivaui.Text(c, m.T(i18n.AISectionContext)).Bold()
		m.fieldLabel(c, i18n.AIRoleLabel)
		vivaui.TextArea(c, &m.aiCtxDraft.Role,
			m.T(i18n.AIRoleLabel), m.T(i18n.AIRolePlaceholder)).Height(48)
		m.fieldLabel(c, i18n.AITeamLabel)
		vivaui.TextArea(c, &m.aiCtxDraft.Team,
			m.T(i18n.AITeamLabel), m.T(i18n.AITeamPlaceholder)).Height(48)
		m.fieldLabel(c, i18n.AIRulesLabel)
		vivaui.TextArea(c, &m.aiCtxDraft.Conventions,
			m.T(i18n.AIRulesLabel), m.T(i18n.AIRulesPlaceholder)).Height(40)
		vivaui.Row(c).Justify(vivaui.End).Children(func() {
			if vivaui.Button(c, m.T(i18n.AISaveContext)).Clicked() {
				c.After(m.saveAIContext)
			}
		})
	})
}

func (m *Model) aiWorkloadSection(c vivaui.C) {
	vivaui.Column(c).FillWidth().Radius(10).Pad(12).Gap(6).MarginBottom(10).
		Background(aiSectionBackground(c)).Children(func() {
		vivaui.Text(c, m.T(i18n.AISectionWorkload)).Bold()
		if len(m.aiWorkload.Owners) == 0 {
			vivaui.Text(c, m.T(i18n.AIWorkloadEmpty)).Muted().MaxLines(2)
			return
		}
		// Column headings share the exact widths of the rows below so each
		// number can be read against its own metric.
		m.workloadHeader(c)
		for _, o := range m.aiWorkload.Owners {
			vivaui.Row(c).Gap(8).Items(vivaui.Center).PadY(3).Children(func() {
				vivaui.Text(c, "@"+o.Name).Bold().Width(180).Ellipsis()
				vivaui.Text(c, strconv.Itoa(o.Pending)).Width(70)
				vivaui.Text(c, strconv.Itoa(o.Q1)).Width(70)
				vivaui.Text(c, strconv.Itoa(o.Overdue)).Width(70)
				vivaui.Text(c, strconv.Itoa(o.Completed7Days)).Width(110)
			})
		}
	})
}

func (m *Model) aiRubricSection(c vivaui.C) {
	vivaui.Column(c).FillWidth().Radius(10).Pad(12).Gap(6).MarginBottom(10).
		Background(aiSectionBackground(c)).Children(func() {
		vivaui.Text(c, m.T(i18n.AISectionRubric)).Bold()
		vivaui.Text(c, m.T(i18n.AIRubricText)).Muted().MaxLines(0)
	})
}

func (m *Model) workloadHeader(c vivaui.C) {
	vivaui.Row(c).Gap(8).Items(vivaui.Center).PadY(3).Children(func() {
		vivaui.Text(c, m.T(i18n.AIWorkloadOwner)).Bold().Muted().Width(180)
		vivaui.Text(c, m.T(i18n.AIWorkloadPending)).Bold().Muted().Width(70)
		vivaui.Text(c, m.T(i18n.AIWorkloadQ1)).Bold().Muted().Width(70)
		vivaui.Text(c, m.T(i18n.AIWorkloadOverdue)).Bold().Muted().Width(70)
		vivaui.Text(c, m.T(i18n.AIWorkloadDone7)).Bold().Muted().Width(110)
	})
}

// starBar renders a 10-star score as filled and hollow stars plus its number.
func starBar(score int) string {
	if score < 1 {
		score = 1
	}
	if score > ai.StarsMax {
		score = ai.StarsMax
	}
	return repeat('★', score) + repeat('☆', ai.StarsMax-score) + " " + strconv.Itoa(score)
}

func repeat(r rune, n int) string {
	out := make([]rune, n)
	for i := range out {
		out[i] = r
	}
	return string(out)
}
