package ui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	vivaui "github.com/vivaui/viva/ui"
)

// AI resource-list actions consumed on the paint thread by syncAI.
const (
	aiActionNone = iota
	aiActionAdd
	aiActionDelete
	aiActionActivate
	aiActionSelect
	aiActionSave
)

func (m *Model) loadAIConfig() {
	m.aiConfig = ai.Load(m.repo)
	m.aiEditID = m.aiConfig.ActiveID
	m.syncAIDraft()
}

// aiCallContext gives each model request the user's configured timeout, which
// is long enough for local models that need time to load and compute.
func (m *Model) aiCallContext() (context.Context, context.CancelFunc) {
	seconds := m.aiTimeoutSeconds
	if seconds < ai.MinTimeoutSeconds {
		seconds = ai.DefaultTimeoutSeconds
	}
	return context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
}

// saveAITimeout validates and persists the timeout typed on the settings page.
func (m *Model) saveAITimeout() bool {
	n, err := strconv.Atoi(strings.TrimSpace(m.aiTimeoutText))
	if err != nil || n < ai.MinTimeoutSeconds || n > ai.MaxTimeoutSeconds {
		m.aiTimeoutError = fmt.Sprintf("%s (%d–%d)", m.T(i18n.AITimeoutInvalid), ai.MinTimeoutSeconds, ai.MaxTimeoutSeconds)
		return false
	}
	m.aiTimeoutError = ""
	m.aiTimeoutSeconds = n
	m.aiTimeoutText = strconv.Itoa(n)
	_ = ai.SaveTimeoutSeconds(m.repo, n)
	return true
}

func (m *Model) syncAIDraft() {
	p := m.aiConfig.Active(m.aiEditID)
	m.aiDraft = p
	m.aiSignature = aiSignature(p)
}

func aiSignature(p ai.Profile) string {
	return strings.Join([]string{p.ID, p.Name, p.BaseURL, p.APIKey, p.Model}, "\x00")
}

// saveAIContext persists the edited role/team context from the AI settings page.
func (m *Model) saveAIContext() {
	m.aiContext = m.aiCtxDraft
	_ = ai.SaveContext(m.repo, m.aiContext)
	m.toaster.Show(m.T(i18n.AIContextSaved), "", vivaui.ToastSuccess)
}

// syncAI applies queued CRUD actions from the resource list and form before the
// next paint declares them. It runs on the paint thread.
func (m *Model) syncAI() {
	m.collectAIAsync()
	if m.aiAction == aiActionNone {
		return
	}
	action := m.aiAction
	m.aiAction = aiActionNone
	m.applyAIAction(action)
}

func (m *Model) applyAIAction(action int) {
	switch action {
	case aiActionAdd:
		p := ai.Profile{
			ID:      ai.NewID(m.aiConfig.Profiles),
			Name:    fmt.Sprintf(m.T(i18n.AIProfileName), len(m.aiConfig.Profiles)+1),
			BaseURL: "http://127.0.0.1:11434/v1",
		}
		m.aiConfig.Profiles = append(m.aiConfig.Profiles, p)
		m.aiConfig.ActiveID = p.ID
		m.aiEditID = p.ID
		m.aiStatus = ""
	case aiActionDelete:
		target := m.aiEditID
		if target == "" {
			target = m.aiConfig.ActiveID
		}
		kept := make([]ai.Profile, 0, len(m.aiConfig.Profiles))
		for _, p := range m.aiConfig.Profiles {
			if p.ID != target {
				kept = append(kept, p)
			}
		}
		m.aiConfig.Profiles = kept
		if m.aiConfig.ActiveID == target && len(kept) > 0 {
			m.aiConfig.ActiveID = kept[0].ID
		}
		if m.aiEditID == target || m.aiEditID == "" {
			if m.aiConfig.Active(m.aiConfig.ActiveID).ID != "" {
				m.aiEditID = m.aiConfig.ActiveID
			} else if len(kept) > 0 {
				m.aiEditID = kept[0].ID
			} else {
				m.aiEditID = ""
			}
		}
		m.aiStatus = ""
	case aiActionActivate:
		if m.aiConfig.Active(m.aiPendingID).ID != "" {
			m.aiConfig.ActiveID = m.aiPendingID
			m.aiEditID = m.aiPendingID
			m.aiStatus = ""
		}
	case aiActionSelect:
		if m.aiConfig.Active(m.aiPendingID).ID != "" {
			m.aiEditID = m.aiPendingID
			m.aiStatus = ""
		}
	case aiActionSave:
		if m.aiConfig.Active(m.aiEditID).ID != "" {
			for i := range m.aiConfig.Profiles {
				if m.aiConfig.Profiles[i].ID == m.aiEditID {
					m.aiConfig.Profiles[i] = m.aiDraft
					m.aiConfig.Profiles[i].ID = m.aiEditID
					break
				}
			}
		}
	}
	m.syncAIDraft()
	_ = ai.Save(m.repo, m.aiConfig)
}

func (m *Model) setAIEnabled(on bool) {
	m.aiConfig.Enabled = on
	_ = ai.Save(m.repo, m.aiConfig)
	if !on {
		m.clearAISuggestion()
	}
}

// aiSaveDraft is the validated editor snapshot waiting for save-time
// classification. The task is written only after the model answers (or fails).
type aiSaveDraft struct {
	input     ai.Input
	title     string
	notes     string
	due       *time.Time
	dueText   string
	tags      string
	quadrant  model.Quadrant
	editingID int64
}

func (m *Model) langCode() string {
	return m.lang.Code()
}

func (m *Model) wakeAI() {
	if m.aiInvalidator != nil {
		m.aiInvalidator.Invalidate()
	}
}

// testAIConnection runs a fixed classification against the current form draft
// so the endpoint, model, key and response format are verified at once.
func (m *Model) testAIConnection() {
	p := m.aiDraft
	if strings.TrimSpace(p.BaseURL) == "" || strings.TrimSpace(p.Model) == "" {
		m.aiStatus = m.T(i18n.AITestFailed) + ": " + m.T(i18n.AINoProfile)
		return
	}
	m.aiStatus = m.T(i18n.AISuggesting)
	m.wakeAI()
	go func() {
		ctx, cancel := m.aiCallContext()
		defer cancel()
		_, err := m.aiClient.Classify(ctx, p, ai.Input{Title: "修复线上支付失败"})
		var status string
		if err != nil {
			status = m.T(i18n.AITestFailed) + ": " + shortAIError(err)
		} else {
			status = m.T(i18n.AITestOK)
		}
		m.aiMu.Lock()
		m.aiAsyncStatus = status
		m.aiMu.Unlock()
		m.wakeAI()
	}()
}

// requestAISuggestion asks the active model for a quadrant proposal. The result
// is shown for the user to accept; it never writes a task by itself.
func (m *Model) requestAISuggestion(in ai.Input) {
	in.KnownTags = m.tagNames()
	in.Lang = m.langCode()
	if !m.aiConfig.Enabled || m.activeAIProfile().ID == "" {
		m.aiSuggestError = m.T(i18n.AINoProfile)
		return
	}
	if strings.TrimSpace(in.Title) == "" {
		m.aiSuggestError = m.T(i18n.ErrNoTitle)
		return
	}
	p := m.activeAIProfile()
	m.aiMu.Lock()
	m.aiToken++
	token := m.aiToken
	m.aiPending = true
	m.aiSuggestion = nil
	m.aiSuggestError = ""
	m.aiSource = in
	if !m.aiAsyncSave {
		m.aiAsyncSuggestion = nil
		m.aiAsyncErr = ""
	}
	m.aiMu.Unlock()
	m.wakeAI()

	ctx, load := m.aiContext, m.aiWorkload
	go func() {
		callCtx, cancel := m.aiCallContext()
		defer cancel()
		s, err := m.aiClient.ClassifyWithContext(callCtx, p, in, ctx, load)
		m.aiMu.Lock()
		if token == m.aiToken {
			m.aiAsyncSuggestion = &s
			if err != nil {
				m.aiAsyncSuggestion = nil
				m.aiAsyncErr = shortAIError(err)
			}
		}
		m.aiMu.Unlock()
		m.wakeAI()
	}()
}

// requestAISave classifies a validated editor draft on Save and persists it
// once the model responds. On failure it still saves into the chosen quadrant.
func (m *Model) requestAISave(draft aiSaveDraft) {
	draft.input.KnownTags = m.tagNames()
	draft.input.Lang = m.langCode()
	p := m.activeAIProfile()
	m.aiMu.Lock()
	m.aiSaveToken++
	token := m.aiSaveToken
	m.aiPending = true
	m.aiAsyncSuggestion, m.aiAsyncErr = nil, ""
	m.aiAsyncSave = false
	m.aiSaving = &draft
	m.aiMu.Unlock()
	m.toaster.Show(m.T(i18n.AISuggesting), "", vivaui.ToastInfo)
	m.wakeAI()

	ctx, load := m.aiContext, m.aiWorkload
	go func() {
		callCtx, cancel := m.aiCallContext()
		defer cancel()
		s, err := m.aiClient.ClassifyWithContext(callCtx, p, draft.input, ctx, load)
		m.aiMu.Lock()
		if token == m.aiSaveToken {
			m.aiAsyncSave = true
			m.aiAsyncSuggestion = &s
			if err != nil {
				m.aiAsyncSuggestion = nil
				m.aiAsyncErr = shortAIError(err)
			}
		}
		m.aiMu.Unlock()
		m.wakeAI()
	}()
}

// finishAISave applies the model's proposal to the captured draft, writes the
// task and reports the quadrant and recommendation in a toast.
func (m *Model) finishAISave(draft aiSaveDraft, s *ai.Suggestion, errText string) {
	if s != nil {
		applySuggestion(&draft, s)
	}
	if err := m.persistEditor(draft); err != nil {
		m.toaster.Show(err.Error(), "", vivaui.ToastWarning)
		return
	}
	m.refresh()
	if s != nil {
		msg := m.T(i18n.AISavedWithSuggestion) + " Q" + strconv.Itoa(s.Quadrant) +
			" · " + starBar(s.Recommended) + " · " + s.Reason
		m.toaster.Show(msg, "", vivaui.ToastSuccess)
	} else {
		msg := m.T(i18n.AISuggestError) + ": " + errText + " · " + m.T(i18n.ToastSaved)
		m.toaster.Show(msg, "", vivaui.ToastWarning)
	}
}

// collectAIAsync publishes background results on the paint thread.
func (m *Model) collectAIAsync() {
	m.aiMu.Lock()
	defer m.aiMu.Unlock()
	if m.aiAsyncStatus != "" {
		m.aiStatus = m.aiAsyncStatus
		m.aiAsyncStatus = ""
	}
	if m.aiAsyncSuggestion != nil || m.aiAsyncErr != "" {
		m.aiPending = false
		s, errText, isSave := m.aiAsyncSuggestion, m.aiAsyncErr, m.aiAsyncSave
		m.aiAsyncSuggestion, m.aiAsyncErr, m.aiAsyncSave = nil, "", false
		if isSave {
			if saving := m.aiSaving; saving != nil {
				m.aiSaving = nil
				m.finishAISave(*saving, s, errText)
			}
		} else {
			m.aiSuggestion = s
			m.aiSuggestError = errText
			m.aiScrollToResult = s != nil
		}
	}
}

// aiSuggestionReady reports whether the suggestion matches the current draft.
func (m *Model) aiSuggestionReady(in ai.Input) bool {
	return m.aiSuggestion != nil &&
		m.aiSource.Title == in.Title && m.aiSource.Notes == in.Notes &&
		m.aiSource.Due == in.Due && m.aiSource.Tags == in.Tags
}

func (m *Model) clearAISuggestion() {
	m.aiMu.Lock()
	m.aiToken++
	if !m.aiAsyncSave {
		m.aiPending = false
		m.aiAsyncSuggestion = nil
		m.aiAsyncErr = ""
	}
	m.aiMu.Unlock()
	m.aiSuggestion = nil
	m.aiSuggestError = ""
	m.aiScrollToResult = false
}

// applySuggestion merges a model proposal into a task draft: the quadrant, an
// @owner tag plus suggested tags, and an optional due date. The user's own title
// is never overwritten.
func applySuggestion(d *aiSaveDraft, s *ai.Suggestion) {
	if q := model.Quadrant(s.Quadrant); q.Valid() {
		d.quadrant = q
	}
	names := parseTags(d.tags)
	if s.Owner != "" {
		ownerTag := "@" + s.Owner
		if !containsName(names, s.Owner) && !containsName(names, ownerTag) {
			names = append(names, ownerTag)
		}
	}
	for _, tag := range parseTags(s.Tags) {
		tag = strings.TrimSpace(tag)
		if strings.HasPrefix(tag, "@") {
			if owner := ai.NormalizeOwner(tag); owner != "" {
				tag = "@" + owner
			}
		}
		if !containsName(names, tag) {
			names = append(names, tag)
		}
	}
	d.tags = strings.Join(names, ", ")
	if d.due == nil && s.Due != "" {
		if due, ok := parseDueDate(s.Due); ok && due != nil {
			d.due = due
		}
	}
	if strings.TrimSpace(d.title) == "" && s.Title != "" {
		d.title = s.Title
	}
}

// acceptAISuggestion applies a previewed suggestion to the open editor. It sets
// aiSaveSkip so pressing Save does not classify the same draft a second time.
func (m *Model) acceptAISuggestion() {
	s := m.aiSuggestion
	if s == nil {
		return
	}
	draft := aiSaveDraft{
		title:    m.edTitle,
		due:      nil,
		dueText:  m.edDueField.Text(),
		tags:     m.edTagsText,
		quadrant: m.edQuadrant,
	}
	if due, ok := parseDueDate(draft.dueText); ok {
		draft.due = due
	}
	applySuggestion(&draft, s)
	m.edTitle = draft.title
	m.edQuadrant = draft.quadrant
	m.edTagsText = draft.tags
	if draft.due != nil && strings.TrimSpace(draft.dueText) == "" {
		m.edDueField.SetText(formatDue(draft.due))
	}
	m.aiSaveSkip = true
	m.clearAISuggestion()
}

func shortAIError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if len(msg) > 120 {
		msg = msg[:120]
	}
	return msg
}
