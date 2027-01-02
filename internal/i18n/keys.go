// Package i18n provides the bilingual (Chinese/English) string table for the
// application. The default language is Chinese; the user can switch at runtime.
package i18n

// Lang identifies a UI language.
type Lang int

const (
	// ZH is Simplified Chinese, the default.
	ZH Lang = iota
	// EN is English.
	EN
)

// All lists the selectable languages in board order.
var All = []Lang{ZH, EN}

// String returns a compact human label for the language switch.
func (l Lang) String() string {
	switch l {
	case EN:
		return "En"
	default:
		return "中"
	}
}

// Key identifies a translatable string.
type Key int

const (
	// Quadrant names.
	Q1Name Key = iota
	Q1Desc
	Q2Name
	Q2Desc
	Q3Name
	Q3Desc
	Q4Name
	Q4Desc
	// Toolbar.
	ToolbarSearch
	ToolbarSearchPlaceholder
	ToolbarAllTags
	ToolbarFilterTag
	ToolbarSettings
	// Appearance and MCP settings.
	ThemeSystem
	ThemeLight
	ThemeDark
	SettingsPageHint
	SettingsLanguage
	SettingsTheme
	SettingsMCP
	SettingsMCPAddress
	SettingsMCPOn
	SettingsMCPOff
	SettingsMCPHint
	SettingsMCPCmdHint
	SettingsMCPError
	SettingsMCPRemote
	SettingsMCPRemoteHint
	SettingsMCPLocalToken
	SettingsMCPLocalTokenHint
	SettingsMCPToken
	SettingsMCPTokenShow
	SettingsMCPTokenHide
	SettingsMCPRegenerate
	SettingsMCPLANURL
	SettingsMCPLANNone
	// Layout modes and custom fields.
	SettingsLayout
	SettingsFields
	LayoutRelaxed
	LayoutCompact
	LayoutMinimal
	LayoutCustom
	FieldDone
	// Views.
	ViewBoard
	ViewList
	ViewStats
	ViewTags
	ViewTrash
	ViewAI
	// Trash.
	TrashHint
	TrashEmpty
	TrashDeleted
	TrashRestore
	TrashPurge
	TrashEmptyButton
	ToastRestored
	ToastPurged
	// Tag maintenance.
	TagsHint
	TagsEmpty
	TagsCount
	TagsActions
	TagsRename
	TagsNewNamePlaceholder
	TagsMergeHint
	ToastTagRenamed
	ToastTagDeleted
	ErrEmptyTag
	// List view columns.
	ListColTitle
	ListColTags
	ListColNotes
	ListColCreated
	ListColDue
	ListColCompleted
	// List sorting.
	ListSort
	ListSortDefault
	ListSortDue
	ListSortAdded
	ListSortCompleted
	ListShowCompleted
	ListShowCompletedShort
	// Task detail popover.
	DetailButton
	DetailQuadrant
	DetailDue
	DetailAdded
	DetailCompleted
	DetailTags
	DetailMarkDone
	DetailMarkUndone
	// Task editor.
	EditorNewTitle
	EditorEditTitle
	EditorFieldName
	EditorFieldNotes
	EditorFieldQuadrant
	EditorFieldDue
	EditorFieldTags
	EditorPlaceholderTitle
	EditorPlaceholderNotes
	EditorPlaceholderTags
	EditorSave
	EditorCancel
	EditorDelete
	// Task row.
	RowOverdue
	RowDueToday
	// Stats.
	StatsTotal
	StatsDone
	StatsPending
	StatsCompletion
	StatsByQuadrant
	StatsLast7Days
	StatsCompletedLast7
	StatsPageHint
	// Misc.
	EmptyQuadrant
	Undo
	ToastDeleted
	ToastMoved
	ToastSaved
	ToastError
	ToastReminderTitle
	// Inline title editing on the board.
	InlineTitleHit
	InlineTitleHint
	// AI classification suggestions.
	SettingsAI
	AIEnable
	AIPrivacyHint
	AIPrivacyShort
	AIProfile
	AIProfileName
	AIActiveTag
	AIActivate
	AIEditProfile
	AIPlaceholderName
	AIPlaceholderBaseURL
	AIPlaceholderKey
	AIPlaceholderModel
	AITest
	AITestOK
	AITestFailed
	AISuggest
	AISuggesting
	AISuggestUse
	AISuggestQuadrant
	AISuggestTags
	AISuggestDue
	AIReason
	AINone
	AISuggestError
	AINoProfile
	AIEmptyProfiles
	AIAddProfile
	AIDeleteProfile
	// AI settings page, workload and dual scores.
	AITimeout
	AITimeoutHint
	AITimeoutInvalid
	AITimeoutSave
	AIOpenSettings
	AISettingsHint
	AISectionEndpoints
	AISectionContext
	AISectionWorkload
	AISectionRubric
	AIRoleLabel
	AIRolePlaceholder
	AITeamLabel
	AITeamPlaceholder
	AIRulesLabel
	AIRulesPlaceholder
	AISaveContext
	AIContextSaved
	AIWorkloadEmpty
	AIWorkloadOwner
	AIWorkloadPending
	AIWorkloadQ1
	AIWorkloadOverdue
	AIWorkloadDone7
	AIRubricText
	AIConfidence
	AIOwnerFit
	AIRecommended
	AIOwnerSuggest
	AISelf
	AILowHint
	// Quadrant palette presets and custom colours.
	SettingsPalette
	SettingsQuadrantColors
	PaletteHint
	PaletteDefault
	PaletteDeepBlue
	PaletteGraphite
	PaletteInkGreen
	PaletteAmberBrown
	PalettePurpleNight
	PaletteMorningWhite
	PaletteCustom
	PaletteCustomChoice
	ColorInvalid
	// Automatic updates.
	SettingsUpdate
	SettingsUpdateHint
	SettingsUpdateCheckAuto
	SettingsUpdateCheckAutoHint
	SettingsUpdateDownloadAuto
	SettingsUpdateDownloadAutoHint
	SettingsUpdateInstallAuto
	SettingsUpdateInstallAutoHint
	SettingsUpdateCurrent
	SettingsUpdateCheck
	SettingsUpdateChecking
	SettingsUpdateUpToDate
	SettingsUpdateAvailable
	SettingsUpdateReady
	SettingsUpdateReadyBody
	SettingsUpdateDownload
	SettingsUpdateInstallNow
	SettingsUpdateDownloading
	SettingsUpdateInstalling
	SettingsUpdateSkip
	SettingsUpdateLater
	SettingsUpdateError
	SettingsUpdateInstallError
	SettingsUpdateQuarantineHint
	SettingsUpdateNotes
	SettingsUpdateManualHint
	// Errors.
	ErrNoTitle
	ErrBadDue
)
