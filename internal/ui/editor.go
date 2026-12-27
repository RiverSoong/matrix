package ui

import (
	"strconv"
	"time"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	"github.com/vivaui/viva/components"
	vivaui "github.com/vivaui/viva/ui"
)

const (
	editorDrawerWidth = 520
	editorDrawerPad   = 16
)

// editorDrawer renders the task editor as a drawer on the right edge: title,
// notes, quadrant, due date and tags. The open flag is shared with the model so
// both the board (open editor on a click) and the drawer itself (close on
// dismiss) stay in sync.
func (m *Model) editorDrawer(c vivaui.C) {
	if vivaui.Drawer(c, &m.editorOpen, m.editorTitle(), vivaui.DrawerSpec{Side: vivaui.DrawerRight, Size: editorDrawerWidth},
		func() { m.editorBody(c, editorDrawerWidth-2*editorDrawerPad) }, func() { m.editorFooter(c) }) {
		// Dismissed (Esc or the close button): abandon the draft.
		m.closeEditor()
	}
}

func (m *Model) editorTitle() string {
	if m.editingID != 0 {
		return m.T(i18n.EditorEditTitle)
	}
	return m.T(i18n.EditorNewTitle)
}

func (m *Model) editorBody(c vivaui.C, contentWidth float32) {
	body := func() {
		vivaui.Column(c).FillWidth().Gap(8).Children(func() {
			m.fieldLabel(c, i18n.EditorFieldName)
			vivaui.TextField(c, &m.edTitle, m.T(i18n.EditorFieldName), m.T(i18n.EditorPlaceholderTitle))

			m.fieldLabel(c, i18n.EditorFieldNotes)
			vivaui.TextArea(c, &m.edNotes, m.T(i18n.EditorFieldNotes), m.T(i18n.EditorPlaceholderNotes)).Height(48)

			m.fieldLabel(c, i18n.EditorFieldQuadrant)
			m.quadrantPicker(c, contentWidth)

			// Due date: the field edits a *Field the model keeps, so its text and caret
			// survive every repaint. Just before it is declared the digits are re-laid
			// out with the dashes of YYYY-MM-DD filled in, so typing "20260" shows
			// "2026-0" without the user ever typing a dash. Viva paints the field from
			// the editor, so the reformatted text appears in the same frame.
			m.fieldLabel(c, i18n.EditorFieldDue)
			m.autoDashDue()
			vivaui.TextField(c, &m.edDueField, m.T(i18n.EditorFieldDue), "YYYY-MM-DD")

			m.fieldLabel(c, i18n.EditorFieldTags)
			vivaui.TextField(c, &m.edTagsText, m.T(i18n.EditorFieldTags), m.T(i18n.EditorPlaceholderTags))
			if m.editorError != "" {
				vivaui.Text(c, m.editorError).Color(dangerTextColor())
			}
			m.aiSuggestionPreview(c)
		})
	}
	area := vivaui.Scroll(c).Fill()
	if m.aiScrollToResult {
		// A suggestion can land below the fold in a short window; reveal it once.
		area.ScrollState().ScrollToEnd()
		m.aiScrollToResult = false
	}
	area.Children(body)
}

// aiSuggestionPreview shows the model's quadrant, tags, due date and owner
// proposal for review. The "Smart suggest" trigger lives in the footer beside
// Cancel and Save; pressing Save otherwise classifies the draft automatically.
func (m *Model) aiSuggestionPreview(c vivaui.C) {
	if !m.aiConfig.Enabled || m.activeAIProfile().ID == "" {
		return
	}
	in := ai.Input{
		Title: m.edTitle,
		Notes: m.edNotes,
		Due:   m.edDueField.Text(),
		Tags:  m.edTagsText,
	}
	if m.aiSuggestionReady(in) {
		m.aiSuggestionBody(c, m.aiSuggestion)
	} else if m.aiSuggestError != "" {
		vivaui.Text(c, m.T(i18n.AISuggestError)+": "+m.aiSuggestError).
			Color(dangerTextColor()).MaxLines(2)
	}
}

func (m *Model) aiSuggestionBody(c vivaui.C, s *ai.Suggestion) {
	vivaui.Column(c).FillWidth().Radius(8).Pad(8).Gap(6).
		Background(aiSectionBackground(c)).Children(func() {
		due := s.Due
		if due == "" {
			due = m.T(i18n.AINone)
		}
		tags := s.Tags
		if tags == "" {
			tags = m.T(i18n.AINone)
		}
		owner := s.Owner
		if owner == "" {
			owner = m.T(i18n.AISelf)
		} else {
			owner = "@" + owner
		}
		fit := s.MyFit
		if s.Owner != "" {
			fit = s.OwnerFit
		}
		rows := vivaui.TableRows{
			{m.T(i18n.AISuggestQuadrant) + "Q" + strconv.Itoa(s.Quadrant), m.T(i18n.AIConfidence) + starBar(s.Confidence)},
			{m.T(i18n.AISuggestDue) + due, m.T(i18n.AISuggestTags) + tags},
			{m.T(i18n.AIOwnerSuggest) + owner, m.T(i18n.AIOwnerFit) + starBar(fit)},
			{m.T(i18n.AIRecommended) + starBar(s.Recommended), ""},
		}
		vivaui.Table(c, &m.aiSuggestionTable, vivaui.TableSpec{
			Columns:     []components.TableColumn{{Width: 196}, {}},
			Source:      &rows,
			RowHeight:   22,
			FontSize:    10.5,
			CellPadding: 4,
			Striped:     true,
		})
		if s.Reason != "" {
			vivaui.Text(c, m.T(i18n.AIReason)+s.Reason).Muted().MaxLines(2)
		}
		if s.Recommended < ai.AcceptThreshold {
			vivaui.Text(c, m.T(i18n.AILowHint)).Muted().MaxLines(2)
		}
	})
}

// quadrantPicker shows the four quadrants in a 2x2 grid. A single four-way
// segmented row cannot fit the longer English names without clipping.
func (m *Model) quadrantPicker(c vivaui.C, contentWidth float32) {
	// Fixed equal widths: Grow(1) hands out only leftover room, so longer
	// localized labels would make their own button wider than the others.
	width := (contentWidth - 6) / 2
	vivaui.Column(c).FillWidth().Gap(6).Children(func() {
		for start := 0; start < len(model.Quadrants); start += 2 {
			end := min(start+2, len(model.Quadrants))
			vivaui.Row(c).Fill().Gap(6).Children(func() {
				for _, q := range model.Quadrants[start:end] {
					q := q
					btn := vivaui.Button(c, m.quadrantName(q)).Outline().Width(width)
					if m.edQuadrant == q {
						btn = btn.Secondary()
					}
					if btn.Clicked() {
						m.edQuadrant = q
					}
				}
			})
		}
	})
}

// fieldLabel draws a visible caption above a form control. TextField's label
// argument is only an accessibility name, so it is not painted on its own.
func (m *Model) fieldLabel(c vivaui.C, key i18n.Key) {
	vivaui.Text(c, m.T(key)).Bold().Muted()
}

func (m *Model) editorFooter(c vivaui.C) {
	vivaui.Row(c).Gap(8).Justify(vivaui.End).Children(func() {
		if vivaui.Button(c, m.T(i18n.EditorSave)).Clicked() {
			m.saveEditor()
		}
		if m.aiConfig.Enabled && m.activeAIProfile().ID != "" {
			in := ai.Input{
				Title: m.edTitle,
				Notes: m.edNotes,
				Due:   m.edDueField.Text(),
				Tags:  m.edTagsText,
			}
			ready := m.aiSuggestionReady(in)
			label := m.T(i18n.AISuggest)
			switch {
			case m.aiPending:
				label = m.T(i18n.AISuggesting)
			case ready:
				label = m.T(i18n.AISuggestUse)
			}
			btn := vivaui.Button(c, label).Outline()
			if ready && m.aiSuggestion.Recommended < ai.AcceptThreshold {
				btn = btn.Ghost()
			}
			if btn.Clicked() && !m.aiPending {
				if ready {
					m.acceptAISuggestion()
				} else {
					in.KnownTags = m.tagNames()
					m.requestAISuggestion(in)
				}
			}
		}
	})
}

// formatDue renders a due date for the editor field, or "" when there is none.
func formatDue(d *time.Time) string {
	if d == nil {
		return ""
	}
	return d.Format(dateLayout)
}

// autoDashDue fills in the dashes of the due field as the digits are typed:
// "20260" becomes "2026-0" and "20260115" becomes "2026-01-15". The user never
// types a dash. It runs before the field is declared so Viva paints the
// reformatted text in the same frame; SetText also parks the caret at the end,
// which is where left-to-right date typing wants it.
func (m *Model) autoDashDue() {
	raw := m.edDueField.Text()
	if formatted := autoDash(raw); formatted != raw {
		m.edDueField.SetText(formatted)
	}
}

// autoDash keeps only the digits of text and reinserts the dashes of a date,
// YYYY-MM-DD, keeping at most eight. Up to four digits stay bare; five or six
// gain one dash; seven or eight gain two.
func autoDash(text string) string {
	s := string(dueDigits(text))
	switch {
	case len(s) <= 4:
		return s
	case len(s) <= 6:
		return s[:4] + "-" + s[4:]
	default:
		return s[:4] + "-" + s[4:6] + "-" + s[6:]
	}
}

// dueDigits keeps the first eight digits of text, in order, dropping every other
// rune. It is what both the auto-dash layout and the date parser read.
func dueDigits(text string) []byte {
	digits := make([]byte, 0, 8)
	for i := 0; i < len(text) && len(digits) < 8; i++ {
		if b := text[i]; b >= '0' && b <= '9' {
			digits = append(digits, b)
		}
	}
	return digits
}

// parseDueDate reads the editor's due-date text and returns the day it names.
// Only the digits matter — "2026-01-15", "2026/01/15" and "20260115" name the
// same day — so the text is reduced to its digits first. An empty field means no
// due date (nil, true); anything that is not eight digits forming a real
// calendar day is invalid (nil, false), so saveEditor can ask the user to fix it.
func parseDueDate(text string) (*time.Time, bool) {
	digits := dueDigits(text)
	if len(digits) == 0 {
		return nil, true
	}
	if len(digits) != 8 {
		return nil, false
	}
	year := int(digits[0]-'0')*1000 + int(digits[1]-'0')*100 + int(digits[2]-'0')*10 + int(digits[3]-'0')
	month := int(digits[4]-'0')*10 + int(digits[5]-'0')
	day := int(digits[6]-'0')*10 + int(digits[7]-'0')
	d := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local)
	if int(d.Month()) != month || d.Day() != day {
		return nil, false // e.g. February 30
	}
	return &d, true
}
