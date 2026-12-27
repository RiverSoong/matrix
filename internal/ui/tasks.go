package ui

import (
	"strings"
	"time"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

// reportError shows persistence or domain failures instead of dropping them.
func (m *Model) reportError(err error) {
	if err != nil {
		m.toaster.Show(m.T(i18n.ToastError), err.Error(), vivaui.ToastWarning)
	}
}

// persistSetting saves a preference and reports any failure.
func (m *Model) persistSetting(key, value string) {
	m.reportError(m.repo.SetSetting(key, value))
}

// beginInlineTitle opens an inline title edit on the board, seeded with the
// current title. Any open detail popover for the task is closed first.
func (m *Model) beginInlineTitle(id int64, title string) {
	*m.detailToggle(id) = false
	m.inlineID = id
	m.inlineFocused = false
	m.inlineField.SetText(title)
}

// cancelInlineTitle abandons the board's inline title edit.
func (m *Model) cancelInlineTitle() {
	m.inlineID = 0
	m.inlineFocused = false
}

// commitInlineTitle saves the inline edit to the repository. An empty title
// means the user cleared the field and left it, so the edit is abandoned.
func (m *Model) commitInlineTitle(id int64) {
	title := strings.TrimSpace(m.inlineField.Text())
	if title == "" {
		m.cancelInlineTitle()
		return
	}
	t, err := m.repo.Get(id)
	if err != nil {
		m.cancelInlineTitle()
		m.reportError(err)
		return
	}
	if title != t.Title {
		t.Title = title
		if err := m.repo.Update(&t); err != nil {
			m.toaster.Show(err.Error(), "", vivaui.ToastWarning)
			return
		}
	}
	m.cancelInlineTitle()
	m.refresh()
	m.toaster.Show(m.T(i18n.ToastSaved), "", vivaui.ToastSuccess)
}

// openEditor opens the task drawer for a new task or an existing one.
func (m *Model) openEditor(q model.Quadrant, task *model.Task) {
	m.cancelInlineTitle()
	m.editorOpen = true
	m.editorError = ""
	if task != nil {
		m.editingID = task.ID
		m.edTitle = task.Title
		m.edNotes = task.Notes
		m.edQuadrant = task.Quadrant
		m.edDueField.SetText(formatDue(task.Due))
		m.edTagsText = joinTags(task.Tags)
	} else {
		m.editingID = 0
		m.edTitle = ""
		m.edNotes = ""
		m.edQuadrant = q
		m.edDueField.SetText("")
		m.edTagsText = ""
	}
}

// joinTags renders a task's tags as the comma-separated editor text.
func joinTags(tags []model.Tag) string {
	names := make([]string, 0, len(tags))
	for _, t := range tags {
		names = append(names, t.Name)
	}
	return strings.Join(names, ", ")
}

// closeEditor dismisses the editor without saving.
func (m *Model) closeEditor() {
	m.editorOpen = false
	m.editingID = 0
	m.editorError = ""
	m.aiSaveSkip = false
	m.clearAISuggestion()
}

// saveEditor validates the draft and persists it. When AI is enabled and the
// user has not already previewed and accepted a suggestion, pressing Save asks
// the active model to classify the draft and saves it into the proposed
// quadrant; a failing or offline endpoint falls back to the chosen quadrant.
func (m *Model) saveEditor() {
	title := strings.TrimSpace(m.edTitle)
	if title == "" {
		m.editorError = m.T(i18n.ErrNoTitle)
		return
	}
	// Parse the due text now: an empty field means no due date, an unparseable
	// one is an error the user can fix. The field's editor keeps what was typed,
	// so parsing here is safe.
	due, ok := parseDueDate(m.edDueField.Text())
	if !ok {
		m.editorError = m.T(i18n.ErrBadDue)
		return
	}
	draft := aiSaveDraft{
		input: ai.Input{
			Title: title,
			Notes: m.edNotes,
			Due:   m.edDueField.Text(),
			Tags:  m.edTagsText,
		},
		title:     title,
		notes:     m.edNotes,
		due:       due,
		tags:      m.edTagsText,
		quadrant:  m.edQuadrant,
		editingID: m.editingID,
	}
	if m.aiConfig.Enabled && m.activeAIProfile().ID != "" && !m.aiSaveSkip {
		m.closeEditor()
		m.requestAISave(draft)
		return
	}
	if err := m.persistEditor(draft); err != nil {
		m.editorError = err.Error()
		m.editorOpen = true
		m.editingID = draft.editingID
		return
	}
	m.closeEditor()
	m.refresh()
	m.toaster.Show(m.T(i18n.ToastSaved), "", vivaui.ToastSuccess)
}

// persistEditor creates or updates one task from a validated editor draft.
func (m *Model) persistEditor(d aiSaveDraft) error {
	if d.editingID == 0 {
		t := model.Task{
			Title:    d.title,
			Notes:    d.notes,
			Quadrant: d.quadrant,
			Due:      d.due,
		}
		if err := m.repo.Create(&t); err != nil {
			return err
		}
		for _, name := range parseTags(d.tags) {
			m.reportError(m.repo.AttachTag(t.ID, name))
		}
		return nil
	}
	t, err := m.repo.Get(d.editingID)
	if err != nil {
		return err
	}
	t.Title = d.title
	t.Notes = d.notes
	t.Quadrant = d.quadrant
	t.Due = d.due
	if err := m.repo.Update(&t); err != nil {
		return err
	}
	// Update does not touch tags, so sync them from the editor text: attach
	// the new ones, detach the ones the user removed.
	names := parseTags(d.tags)
	for _, name := range t.Tags {
		if !containsName(names, name.Name) {
			m.reportError(m.repo.DetachTag(t.ID, name.Name))
		}
	}
	for _, name := range names {
		if !containsTagName(t.Tags, name) {
			m.reportError(m.repo.AttachTag(t.ID, name))
		}
	}
	return nil
}

// parseTags splits a tag field on ASCII or Chinese commas (and "、") into
// trimmed, non-empty names. "A，B" and "A,B" both become two tags.
func parseTags(text string) []string {
	parts := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '，' || r == '、'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// containsName reports whether a list of tag names already carries name.
func containsName(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// containsTagName reports whether a task's tags already carry name.
func containsTagName(tags []model.Tag, name string) bool {
	for _, t := range tags {
		if t.Name == name {
			return true
		}
	}
	return false
}

// toggleDone flips a task's done flag.
func (m *Model) toggleDone(id int64, done bool) {
	if err := m.repo.SetDone(id, done, time.Now()); err != nil {
		m.reportError(err)
		return
	}
	if m.inlineID == id {
		m.cancelInlineTitle()
	}
	m.refresh()
}

// deleteTask removes a task and offers an Undo toast.
func (m *Model) deleteTask(id int64) {
	t, err := m.repo.Get(id)
	if err != nil {
		m.reportError(err)
		return
	}
	if err := m.repo.Delete(id); err != nil {
		m.reportError(err)
		return
	}
	if m.inlineID == id {
		m.cancelInlineTitle()
	}
	m.undoTag = nil
	m.undoTask = &t
	m.refresh()
	m.toaster.ShowAction(m.T(i18n.ToastDeleted), "", vivaui.ToastWarning, m.T(i18n.Undo))
}

// restoreTask brings a trashed task back with its original ID and tags.
func (m *Model) restoreTask(id int64) {
	if err := m.repo.RestoreTask(id); err != nil {
		m.reportError(err)
		return
	}
	if m.undoTask != nil && m.undoTask.ID == id {
		m.undoTask = nil
	}
	m.refresh()
	m.toaster.Show(m.T(i18n.ToastRestored), "", vivaui.ToastSuccess)
}

// purgeTask permanently deletes one task from the trash.
func (m *Model) purgeTask(id int64) {
	if err := m.repo.PurgeTask(id); err != nil {
		m.reportError(err)
		return
	}
	m.refresh()
	m.toaster.Show(m.T(i18n.ToastPurged), "", vivaui.ToastWarning)
}

// emptyTrash permanently clears the trash.
func (m *Model) emptyTrash() {
	if err := m.repo.EmptyTrash(); err != nil {
		m.reportError(err)
		return
	}
	m.refresh()
	m.toaster.Show(m.T(i18n.ToastPurged), "", vivaui.ToastWarning)
}

// beginTagRename opens the inline rename field of one tag.
func (m *Model) beginTagRename(id int64, name string) {
	m.tagEditID = id
	m.tagEditError = ""
	m.tagEditField.SetText(name)
}

// cancelTagRename closes the inline rename field without saving.
func (m *Model) cancelTagRename() {
	m.tagEditID = 0
	m.tagEditError = ""
}

// saveTagRename persists the inline rename, merging into an existing tag when
// the new name is already taken.
func (m *Model) saveTagRename(id int64) {
	old := ""
	for _, tc := range m.tagCounts {
		if tc.ID == id {
			old = tc.Name
			break
		}
	}
	if old == "" {
		m.cancelTagRename()
		return
	}
	newName := strings.TrimSpace(m.tagEditField.Text())
	if newName == "" {
		m.tagEditError = m.T(i18n.ErrEmptyTag)
		return
	}
	if newName == old {
		m.cancelTagRename()
		return
	}
	if err := m.repo.RenameTag(old, newName); err != nil {
		m.tagEditError = err.Error()
		return
	}
	m.cancelTagRename()
	if m.tag == old {
		m.tag = newName
	}
	m.refresh()
	m.toaster.Show(m.T(i18n.ToastTagRenamed), "", vivaui.ToastSuccess)
}

// deleteTag removes a tag definition and its task links, offering an Undo toast.
func (m *Model) deleteTag(name string) {
	ids, err := m.repo.DeleteTag(name)
	if err != nil {
		m.reportError(err)
		return
	}
	m.undoTag = &undoTagState{Name: name, TaskIDs: ids}
	m.undoTask = nil
	m.cancelTagRename()
	m.refresh()
	m.toaster.ShowAction(m.T(i18n.ToastTagDeleted), "", vivaui.ToastWarning, m.T(i18n.Undo))
}

// undoLast reverts the most recent tag or task deletion.
func (m *Model) undoLast() {
	if m.undoTag != nil {
		state := *m.undoTag
		for _, id := range state.TaskIDs {
			m.reportError(m.repo.AttachTag(id, state.Name))
		}
		m.undoTag = nil
		m.refresh()
		return
	}
	if m.undoTask != nil {
		m.restoreTask(m.undoTask.ID)
	}
}

// moveTask relocates a task to a quadrant at the end of that quadrant's list.
func (m *Model) moveTask(id int64, q model.Quadrant) {
	if !q.Valid() {
		return
	}
	pos := m.nextPosition(q)
	if err := m.repo.Move(id, q, pos); err != nil {
		return
	}
	m.refresh()
	m.toaster.Show(m.T(i18n.ToastMoved), "", vivaui.ToastSuccess)
}

// nextPosition returns a position after the last task of a quadrant.
func (m *Model) nextPosition(q model.Quadrant) float64 {
	tasks := m.tasks[q]
	if len(tasks) == 0 {
		return 1
	}
	return tasks[len(tasks)-1].Position + 1
}
