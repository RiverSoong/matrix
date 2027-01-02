// Package ui holds the Viva pages and components of the Eisenhower Matrix app.
package ui

import (
	"strings"
	"sync"
	"time"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/store"
	"github.com/riversoong/matrix/internal/update"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	vivaui "github.com/vivaui/viva/ui"
)

// View is one of the top-level screens.
type View int

const (
	ViewBoard View = iota
	ViewList
	ViewStats
	ViewTags
	ViewTrash
	ViewAI
	ViewSettings
)

// AllViews lists the top-level views in tab order.
var AllViews = []View{ViewBoard, ViewList, ViewStats, ViewTags, ViewTrash, ViewAI, ViewSettings}

// ThemeMode selects the window's colour scheme.
type ThemeMode int

const (
	// ThemeSystem follows the operating system's light/dark appearance.
	ThemeSystem ThemeMode = iota
	// ThemeLight forces the light skin.
	ThemeLight
	// ThemeDark forces the dark skin.
	ThemeDark
)

// AllThemes lists the selectable appearance modes in menu order.
var AllThemes = []ThemeMode{ThemeSystem, ThemeLight, ThemeDark}

// ListSort selects the ordering of the list view.
type ListSort int

const (
	// ListSortDefault keeps the repository's quadrant and position order.
	ListSortDefault ListSort = iota
	// ListSortDue orders by due date.
	ListSortDue
	// ListSortAdded orders by creation date.
	ListSortAdded
	// ListSortCompleted orders by completion date.
	ListSortCompleted
)

// AllListSorts lists the selectable list orderings in menu order.
var AllListSorts = []ListSort{ListSortDefault, ListSortDue, ListSortAdded, ListSortCompleted}

// undoTagState remembers a deleted tag and the tasks it was attached to so an
// Undo toast can restore both the tag definition and all of its links.
type undoTagState struct {
	Name    string
	TaskIDs []int64
}

// appearanceState holds persisted look-and-feel preferences. Maintained by
// settings.go, layout.go and palette.go.
type appearanceState struct {
	themeMode      ThemeMode
	palette        Palette
	customColorHex [4]string
	colorEdit      colorDraft
	layout         LayoutMode
	// customFields is a bitmask of TaskField flags for LayoutCustom.
	customFields uint64
	// detailOpen holds one popover flag per task ID so several tasks can
	// declare their own detail popovers without sharing a bound scope.
	detailOpen    map[int64]*bool
	listSort      ListSort
	listSortDesc  bool
	showCompleted bool
	// onThemeChange is wired by Run to apply the native appearance.
	onThemeChange func(ThemeMode)
}

// mcpState holds the in-app MCP server configuration and startup failures.
// Maintained by settings.go.
type mcpState struct {
	mcpEnabled      bool
	mcpRemote       bool
	mcpLocalToken   bool
	mcpPort         int
	mcpToken        string
	mcpTokenDraft   string
	mcpTokenVisible bool
	// mcpError holds the last failure message from starting the MCP server.
	mcpError   string
	onMCPApply func() error
}

// aiState holds optional AI classification configuration, UI drafts, personal
// context and asynchronous suggestion bookkeeping. Maintained by ai.go.
type aiState struct {
	aiConfig          ai.Config
	aiTimeoutSeconds  int
	aiTimeoutText     string
	aiTimeoutError    string
	aiEditID          string // profile selected in the resource list for editing
	aiPendingID       string // profile targeted by a queued list/form action
	aiDraft           ai.Profile
	aiSignature       string
	aiStatus          string
	aiList            vivaui.ListState
	aiConfigOpen      bool
	aiAction          int // queued CRUD action, consumed by syncAI
	aiClient          *ai.Client
	aiInvalidator     *app.Invalidator
	aiSuggestion      *ai.Suggestion
	aiSuggestionTable vivaui.TableState
	aiScrollToResult  bool // scroll the editor body to a newly arrived suggestion
	aiPending         bool
	aiSource          ai.Input
	aiSuggestError    string
	aiMu              sync.Mutex
	aiToken           uint64
	aiAsyncStatus     string
	aiAsyncSuggestion *ai.Suggestion
	aiAsyncErr        string
	// Personal/team context and live @owner workload for smart suggestions.
	aiContext  ai.Context
	aiCtxDraft ai.Context
	aiWorkload ai.Workload
}

// editorState holds transient state for inline board title editing and the
// new/edit task drawer. Maintained by tasks.go and editor.go.
type editorState struct {
	// inlineID is the task whose title is being edited in place on the board;
	// 0 means no edit is active. inlineField holds the editor's text and caret,
	// and inlineFocused tells whether the field has taken focus yet so leaving
	// it can commit the edit exactly once.
	inlineID      int64
	inlineField   vivaui.Field
	inlineFocused bool

	editorOpen bool
	editingID  int64 // 0 means a new task
	edTitle    string
	edNotes    string
	edQuadrant model.Quadrant
	// edDueField is the due-date field's editor, kept in the model so its text
	// and caret survive every repaint. A local variable would be reinitialised
	// each paint and Viva would push the empty value back, clearing the edit.
	// The model also re-lays its digits out with dashes as they are typed.
	edDueField  vivaui.Field
	edTagsText  string // comma-separated tag names
	editorError string
}

// taskDataState holds the tasks, tags, trash and filters loaded from the
// repository, plus undo snapshots. Maintained by refresh and tasks.go.
type taskDataState struct {
	tasks map[model.Quadrant][]model.Task
	// all is every task, used by the list and stats views.
	all       []model.Task
	query     string
	lastQuery string // the query the last refresh used
	tag       string // empty means no tag filter
	tags      []model.Tag
	tagCounts []model.TagCount
	trash     []model.Task
	undoTag   *undoTagState
	// pendingUndo remembers a deleted task so an Undo toast can restore it.
	undoTask *model.Task
}

// interactionState holds scroll/list states, drag bookkeeping and toasts.
// Maintained by page.go, board.go, listview.go and tagsview.go.
type interactionState struct {
	trashList    vivaui.ListState
	tagList      vivaui.ListState
	tagEditID    int64 // 0 means no tag is being renamed
	tagEditField vivaui.Field
	tagEditError string

	// quadrantLists keeps one scrollable list state per quadrant so a crowded
	// quadrant scrolls inside its card instead of spilling into the next one.
	quadrantLists [5]vivaui.ListState
	list          vivaui.ListState

	drag     vivaui.DragState
	dragMap  map[uint64]dragPayload
	dragTask int64 // resolved from the drag source id
	toaster  vivaui.Toaster
}

// updateStage is the current phase of the update dialog. updateDownloaded and
// updateInstallFailed are internal event kinds; only the stages handled by
// updateDialogMeta ever open a dialog.
type updateStage int

const (
	updateIdle updateStage = iota
	updateChecking
	updateFound
	updateDownloaded
	updateReady // a verified installer is about to replace the running app
	updateDownloading
	updateInstalling
	updateInstallFailed
	updateUpToDate
	updateFailed
	updateManualStep
)

// updateEvent is published by background update work and consumed on the UI
// thread by pollUpdate, so UI fields never need a mutex. manual records whether
// the user explicitly asked for the operation, so automatic work stays silent.
type updateEvent struct {
	stage     updateStage
	release   *update.Release
	artifact  string
	progress  float32
	err       string
	manual    bool
	manualMsg string
}

// updateState holds the three independent update tiers, dialog state and
// progress. Maintained by update.go.
type updateState struct {
	autoCheck       bool // tier 1: silent check on launch
	autoDownload    bool // tier 2: silent download + verification
	autoInstall     bool // tier 3: confirm replacement, then install
	updateSkipped   string
	updateCheckedAt time.Time
	updateCfg       update.Config
	updateEvents    chan updateEvent
	updateInv       *app.Invalidator
	updateQuit      func()
	updateOpen      bool
	updateStage     updateStage
	updateRelease   *update.Release
	updateArtifact  string // verified local installer waiting for replacement
	updateProgress  float32
	updateError     string
	updateManualMsg string
}

// Model is everything the window shows. It owns the repository, the language
// and the current view; state is grouped into embedded sub-structs by concern
// so each concern's owning file is easy to find, while call sites keep short
// promoted field access such as m.themeMode. Page reads it; a click or drop
// handled where the control is declared is the only place that changes it.
type Model struct {
	repo store.Repository
	// tree is the window's identity tree, used to detect hover inside a quadrant.
	tree *gfx.Tree

	lang i18n.Lang
	// applied is the snapshot of values last applied to the repository and
	// host; settingDescriptors in settings.go diff against it on each paint.
	applied appliedSettings
	view    View
	// narrowRows is set from the window width each paint: below 820 the board
	// and list drop secondary columns so titles and dates never clip.
	narrowRows bool

	appearanceState
	mcpState
	aiState
	editorState
	taskDataState
	interactionState
	updateState
}

// NewModel builds a model backed by the repository at path. A path of ":memory:"
// is used by tests.
func NewModel(repo store.Repository) *Model {
	m := &Model{repo: repo}
	m.mcpPort = defaultMCPPort()
	m.layout = LayoutCompact
	m.aiClient = ai.NewClient()
	m.lang = i18n.ZH
	m.view = ViewBoard
	m.dragMap = map[uint64]dragPayload{}
	m.updateEvents = make(chan updateEvent, 32)
	m.loadSettings()
	m.refresh()
	return m
}

// SetTree installs the window's identity tree.
func (m *Model) SetTree(tree *gfx.Tree) { m.tree = tree }

// T returns a translated string in the current language.
func (m *Model) T(k i18n.Key) string { return i18n.T(m.lang, k) }

// quadrantName returns the localized name of a quadrant.
func (m *Model) quadrantName(q model.Quadrant) string {
	switch q {
	case model.Q1:
		return m.T(i18n.Q1Name)
	case model.Q2:
		return m.T(i18n.Q2Name)
	case model.Q3:
		return m.T(i18n.Q3Name)
	case model.Q4:
		return m.T(i18n.Q4Name)
	}
	return ""
}

// quadrantDesc returns the localized strategy hint of a quadrant.
func (m *Model) quadrantDesc(q model.Quadrant) string {
	switch q {
	case model.Q1:
		return m.T(i18n.Q1Desc)
	case model.Q2:
		return m.T(i18n.Q2Desc)
	case model.Q3:
		return m.T(i18n.Q3Desc)
	case model.Q4:
		return m.T(i18n.Q4Desc)
	}
	return ""
}

// refresh reloads tasks and tags from the repository according to the filters.
func (m *Model) refresh() {
	m.lastQuery = m.query
	tasks, err := m.repo.Search(m.query, model.QNone, m.tag)
	if err != nil {
		tasks = nil
	}
	m.all = tasks
	m.tags, _ = m.repo.Tags()
	m.tagCounts, _ = m.repo.TagCounts()
	m.trash, _ = m.repo.Trash()
	m.aiWorkload = ai.ComputeWorkload(m.repo, time.Now())
	if m.tag != "" && !containsName(m.tagNames(), m.tag) {
		// The filtered tag was renamed or deleted: clear the filter so the
		// board and list do not end up permanently empty.
		m.tag = ""
	}

	m.tasks = map[model.Quadrant][]model.Task{}
	for _, q := range model.Quadrants {
		m.tasks[q] = nil
	}
	for _, t := range m.all {
		if t.Quadrant.Valid() {
			m.tasks[t.Quadrant] = append(m.tasks[t.Quadrant], t)
		}
	}
}

// WrapOnKey lets Escape cancel an active inline board title edit before the
// rest of the key handling runs.
func (m *Model) WrapOnKey(next func(gfx.KeyEvent) gfx.EventResult) func(gfx.KeyEvent) gfx.EventResult {
	return func(event gfx.KeyEvent) gfx.EventResult {
		if event.Key == gfx.KeyEscape && !event.Release && m.inlineID != 0 {
			m.cancelInlineTitle()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if next != nil {
			return next(event)
		}
		return gfx.EventResult{}
	}
}

// WrapOnShortcut handles the platform's primary new-task shortcut: Cmd+N on
// macOS, Ctrl+N on Windows and Linux (keymap.Primary).
func (m *Model) WrapOnShortcut(next func(gfx.KeyEvent) gfx.EventResult) func(gfx.KeyEvent) gfx.EventResult {
	return func(event gfx.KeyEvent) gfx.EventResult {
		if !event.Release && !event.Repeat && event.Modifiers == keymap.Primary &&
			strings.EqualFold(event.Text, "n") {
			if !m.editorOpen {
				m.aiConfigOpen = false
				m.openEditor(model.Q2, nil)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{Handled: true}
		}
		if next != nil {
			return next(event)
		}
		return gfx.EventResult{}
	}
}
