package ui

import (
	"github.com/riversoong/matrix/internal/settings"
	"strings"

	"github.com/riversoong/matrix/internal/i18n"
)

// LayoutMode selects how much chrome and detail the window shows.
type LayoutMode int

const (
	// LayoutRelaxed is the original generous spacing with the full toolbar.
	LayoutRelaxed LayoutMode = iota
	// LayoutCompact is the default: it tightens spacing and uses icon tabs.
	LayoutCompact
	// LayoutMinimal shows only task titles.
	LayoutMinimal
	// LayoutCustom shows only the task fields the user checks in settings.
	LayoutCustom
)

// AllLayouts lists the selectable layouts in menu order.
var AllLayouts = []LayoutMode{LayoutRelaxed, LayoutCompact, LayoutMinimal, LayoutCustom}

// TaskField is one optional column shown on a task row. The title is always
// visible; these flags control everything else.
type TaskField int

const (
	FieldDone TaskField = iota
	FieldTags
	FieldDetail
	FieldDue
	FieldCreated
	FieldCompleted
)

// AllTaskFields lists the fields a custom layout can toggle, in display order.
var AllTaskFields = []TaskField{
	FieldDone, FieldTags, FieldDetail, FieldDue, FieldCreated, FieldCompleted,
}

func parseLayout(v string) LayoutMode {
	switch v {
	case "relaxed":
		return LayoutRelaxed
	case "minimal":
		return LayoutMinimal
	case "custom":
		return LayoutCustom
	default:
		return LayoutCompact
	}
}

func layoutValue(mode LayoutMode) string {
	switch mode {
	case LayoutCompact:
		return "compact"
	case LayoutMinimal:
		return "minimal"
	case LayoutCustom:
		return "custom"
	default:
		return "relaxed"
	}
}

func fieldBit(f TaskField) uint64 { return 1 << uint(f) }

func parseTaskFields(v string) uint64 {
	var mask uint64
	for _, name := range strings.Split(v, ",") {
		switch strings.TrimSpace(name) {
		case "done":
			mask |= fieldBit(FieldDone)
		case "tags":
			mask |= fieldBit(FieldTags)
		case "detail":
			mask |= fieldBit(FieldDetail)
		case "due":
			mask |= fieldBit(FieldDue)
		case "created":
			mask |= fieldBit(FieldCreated)
		case "completed":
			mask |= fieldBit(FieldCompleted)
		}
	}
	return mask
}

func taskFieldsValue(mask uint64) string {
	names := make([]string, 0, len(AllTaskFields))
	for _, f := range AllTaskFields {
		if mask&fieldBit(f) != 0 {
			names = append(names, taskFieldKey(f))
		}
	}
	return strings.Join(names, ",")
}

func taskFieldKey(f TaskField) string {
	switch f {
	case FieldDone:
		return "done"
	case FieldTags:
		return "tags"
	case FieldDetail:
		return "detail"
	case FieldDue:
		return "due"
	case FieldCreated:
		return "created"
	case FieldCompleted:
		return "completed"
	}
	return ""
}

// detailColumnWidth fits the localized "≡ Details" chip in both the board and
// the list. English is wider than Chinese and needs extra room to avoid clipping.
func (m *Model) detailColumnWidth() float32 {
	if m.lang == i18n.EN {
		return 74
	}
	return 56
}

// compactChrome reports whether the top bar drops the app title in favour of
// the logo plus icon tabs.
func (m *Model) compactChrome() bool { return m.layout != LayoutRelaxed }

// compactSpacing reports whether cards and chrome use tightened padding and gaps.
func (m *Model) compactSpacing() bool { return m.layout != LayoutRelaxed }

// rowPadding returns vertical padding and inter-row gap for task rows. The
// order is relaxed > compact >= minimal/custom: minimal trims fields, and its
// remaining checkbox + title rows sit a little tighter than compact.
func (m *Model) rowPadding() (padY, gapY float32) {
	switch m.layout {
	case LayoutRelaxed:
		return 4, 6
	case LayoutCompact:
		return 3, 4
	default:
		return 2, 3
	}
}

// hasField reports whether one optional task column is visible. The completion
// checkbox is mandatory in every layout; custom layouts choose the remaining
// fields, and the title itself is always visible.
func (m *Model) hasField(f TaskField) bool {
	if f == FieldDone {
		return true
	}
	switch m.layout {
	case LayoutMinimal:
		return false
	case LayoutCustom:
		return m.customFields&fieldBit(f) != 0
	default:
		return true
	}
}

func (m *Model) setCustomField(f TaskField, on bool) {
	if on {
		m.customFields |= fieldBit(f)
	} else {
		m.customFields &^= fieldBit(f)
	}
	m.persistSetting(settings.KeyLayoutFields, taskFieldsValue(m.customFields))
}

func (m *Model) layoutLabel(mode LayoutMode) string {
	switch mode {
	case LayoutCompact:
		return m.T(i18n.LayoutCompact)
	case LayoutMinimal:
		return m.T(i18n.LayoutMinimal)
	case LayoutCustom:
		return m.T(i18n.LayoutCustom)
	default:
		return m.T(i18n.LayoutRelaxed)
	}
}

func (m *Model) taskFieldLabel(f TaskField) string {
	switch f {
	case FieldDone:
		return m.T(i18n.FieldDone)
	case FieldTags:
		return m.T(i18n.ListColTags)
	case FieldDetail:
		return m.T(i18n.DetailButton)
	case FieldDue:
		return m.T(i18n.ListColDue)
	case FieldCreated:
		return m.T(i18n.ListColCreated)
	case FieldCompleted:
		return m.T(i18n.ListColCompleted)
	}
	return ""
}
