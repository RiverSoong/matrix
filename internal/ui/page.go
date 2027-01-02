package ui

import (
	"github.com/riversoong/matrix/internal/settings"
	"os"
	"sync"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/mcp"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	vivaui "github.com/vivaui/viva/ui"
)

// TitlebarHeight is the height of the merged titlebar / view toolbar strip.
// Content starts at y=0 behind a transparent native titlebar, so the toolbar
// occupies what used to be two separate rows: the system titlebar and the
// in-app controls.
const TitlebarHeight float32 = 40

// Run opens the application window and blocks until it closes.
func Run(title string, width, height int, m *Model) error {
	theme := vivaui.LightTheme()
	invalidator := new(app.Invalidator)
	m.aiInvalidator = invalidator
	m.updateInv = invalidator
	syncAppearance(m.ThemeMode(), &theme, invalidator)
	m.onThemeChange = func(mode ThemeMode) {
		syncAppearance(mode, &theme, invalidator)
	}

	// Start the optional in-app MCP endpoint so other agents can manage tasks.
	mcpServer := mcp.New(m.repo)
	var stopMCP func()
	m.onMCPApply = func() error {
		if stopMCP != nil {
			stopMCP()
			stopMCP = nil
		}
		if !m.MCPEnabled() {
			return nil
		}
		stop, _, err := mcpServer.StartHTTPWithOptions(mcp.HTTPOptions{
			Addr:              m.mcpListenAddr(),
			Token:             m.mcpToken,
			RequireLocalToken: m.mcpLocalToken,
		})
		if err != nil {
			return err
		}
		stopMCP = stop
		return nil
	}
	if m.MCPEnabled() {
		if err := m.onMCPApply(); err != nil {
			m.mcpError = err.Error()
			m.mcpEnabled = false
			m.persistSetting(settings.KeyMCPEnabled, "0")
		}
	}
	m.applied.mcpConfig = m.mcpRuntimeKey()

	tree := new(gfx.Tree)
	m.SetTree(tree)
	page := vivaui.NewPage(vivaui.PageConfig{View: m.Page, Theme: &theme, Tree: tree})
	stopWatch := app.WatchSystemAppearance(func() {
		if m.ThemeMode() == ThemeSystem {
			syncAppearance(ThemeSystem, &theme, invalidator)
			invalidator.Invalidate()
		}
	})
	// Closing the red traffic light hides the window instead of ending the
	// process: the in-app MCP endpoint, reminders and trash cleanup keep
	// running in the background, and clicking the Dock icon shows the window
	// again. Only Cmd+Q (or exiting the process) ends the application loop.
	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			stopWatch()
			if stopMCP != nil {
				stopMCP()
			}
			app.SetNativeAppearance(app.AppearanceUnknown)
		})
	}
	return app.RunApplication(func(application *app.Application) error {
		cfg := page.Config(app.Config{
			Title:          title,
			Width:          width,
			Height:         height,
			MinWidth:       720,
			MinHeight:      520,
			WindowMode:     app.WindowCustomTitlebar,
			TitlebarHeight: TitlebarHeight,
			Invalidator:    invalidator,
		})
		cfg.OnKey = m.WrapOnKey(cfg.OnKey)
		cfg.OnShortcut = m.WrapOnShortcut(cfg.OnShortcut)
		cfg.OnClosed = cleanup
		var window *app.Window
		cfg.OnCloseRequest = func(allow func()) {
			window.Hide()
		}
		w, err := application.OpenWindow(cfg, new(gfx.Canvas))
		if err != nil {
			cleanup()
			return err
		}
		window = w
		m.updateQuit = application.Quit
		// Headless layout tests and offline deployments must not make outbound
		// requests on launch.
		if os.Getenv("VIVA_HEADLESS") == "" && os.Getenv("MATRIX_DISABLE_AUTO_UPDATE") == "" {
			m.StartUpdateCheck(true)
		}
		return nil
	})
}

// syncAppearance points the page's theme at the chosen skin and pins the
// native window chrome (traffic lights, menus, dialogs) to match. In system
// mode the native chrome follows the OS and the page picks up its appearance.
func syncAppearance(mode ThemeMode, theme *vivaui.Theme, inv *app.Invalidator) {
	native := app.AppearanceUnknown
	switch mode {
	case ThemeLight:
		*theme = vivaui.LightTheme()
		native = app.AppearanceLight
	case ThemeDark:
		*theme = vivaui.DarkTheme()
		native = app.AppearanceDark
	default:
		if app.SystemAppearance() == app.AppearanceDark {
			*theme = vivaui.DarkTheme()
		} else {
			*theme = vivaui.LightTheme()
		}
	}
	app.SetNativeAppearance(native)
	inv.Invalidate()
}

// Page is the window's paint function. It runs on every repaint and reads the
// model; a click or drop handled where the control is declared changes the model.
func (m *Model) Page(c vivaui.C) {
	m.narrowRows = c.Bounds().Width < narrowWindowWidth
	m.pollUpdate()
	m.syncSettings()
	m.refresh()
	if m.view != ViewBoard && m.inlineID != 0 {
		m.cancelInlineTitle()
	}

	leading, trailing := app.TitlebarInsets()
	vivaui.Column(c).Fill().Children(func() {
		m.titlebar(c, leading, trailing)
		// A hairline in the theme's border colour separates the titlebar from
		// the view beneath it.
		vivaui.Divider(c)
		switch m.view {
		case ViewBoard:
			m.board(c)
		case ViewList:
			m.listView(c)
		case ViewStats:
			m.stats(c)
		case ViewTags:
			m.tagsView(c)
		case ViewTrash:
			m.trashView(c)
		case ViewAI:
			m.aiView(c)
		case ViewSettings:
			m.settingsView(c)
		}
		m.editorDrawer(c)
		m.aiConfigDrawer(c)
		m.updateDialog(c)
	})

	// Toasts must be declared last so the Undo action can be handled after the
	// toast has been drawn; Acted reports the button pressed in an earlier paint.
	vivaui.Toasts(c, &m.toaster)
	if id, acted := m.toaster.Acted(); acted {
		m.toaster.Close(id)
		m.undoLast()
	}
}

// titlebar renders the custom-titlebar strip: view tabs (including Settings),
// search and tag filter. The whole strip moves the window while its child
// controls still handle their own presses. Leading/trailing
// insets keep controls clear of the macOS traffic lights and the Viva-drawn
// window buttons on Windows and Linux.
func (m *Model) titlebar(c vivaui.C, leading, trailing float32) {
	compact := m.compactChrome()
	avail := c.Bounds().Width - leading - trailing - 16
	// The native traffic lights / window buttons take part of the strip, so a
	// narrow window switches to icon tabs and tighter fields before controls
	// fall off the edge.
	narrow := avail < 960
	tiny := avail < 720
	gap := float32(5)
	searchWidth := float32(88)
	tagWidth := float32(78)
	if compact {
		gap, searchWidth, tagWidth = 4, 120, 96
	}
	if narrow {
		gap, searchWidth, tagWidth = 3, 64, 62
	}
	if tiny {
		searchWidth = 56
	}
	vivaui.Row(c).
		Height(TitlebarHeight).
		PadLeft(leading + 8).PadRight(trailing + 8).
		Gap(gap).Items(vivaui.Center).
		Background(titlebarBackground(c)).
		MovesWindow().
		Children(func() {
			// View switch: text tabs in relaxed mode, icon-only tabs otherwise
			// or when the titlebar is short on horizontal room.
			if compact || narrow {
				m.iconTabs(c)
			} else {
				vivaui.Tabs(c, &m.view, AllViews, m.viewLabel)
			}

			// The completed-task toggle only belongs to the list view: the board
			// already hides completed tasks. Only the checkbox itself is clickable;
			// the caption text is plain text so clicking near it cannot flip it.
			if m.view == ViewList {
				showCompleted := m.showCompleted
				vivaui.Row(c).Width(124).Gap(6).Items(vivaui.Center).Children(func() {
					if vivaui.Checkbox(c, &showCompleted, "").Label(m.T(i18n.ListShowCompleted)).Changed() {
						m.SetListShowCompleted(showCompleted)
						m.applied.showCompleted = showCompleted
					}
					vivaui.Text(c, m.T(i18n.ListShowCompletedShort)).Muted()
				})
			}
			vivaui.Spacer(c)

			// Search field: TextField writes m.query as the user types and the
			// refresh at the top of Page picks the change up on the next paint. The
			// field needs an explicit width in a row; stretched to fill it, the
			// text area of the row leaves it no room.
			vivaui.TextField(c, &m.query, m.T(i18n.ToolbarSearch), m.T(i18n.ToolbarSearchPlaceholder)).Width(searchWidth)

			// Tag filter; minimal layouts hide it, custom layouts hide it when the
			// tag column is unchecked, and very narrow windows drop it first.
			if !tiny && m.layout != LayoutMinimal && (m.layout != LayoutCustom || m.hasField(FieldTags)) {
				m.tagFilter(c, tagWidth)
			}

		})
}

// titlebarBackground gives the titlebar a subtle tint so the system traffic
// lights and the view controls sit on a coherent surface.
func titlebarBackground(c vivaui.C) vivaui.Color {
	if appearanceIsDark(c.Theme()) {
		return c.Theme().Card
	}
	return c.Theme().Muted
}

func (m *Model) viewLabel(v View) string {
	switch v {
	case ViewBoard:
		return m.T(i18n.ViewBoard)
	case ViewList:
		return m.T(i18n.ViewList)
	case ViewStats:
		return m.T(i18n.ViewStats)
	case ViewTags:
		return m.T(i18n.ViewTags)
	case ViewTrash:
		return m.T(i18n.ViewTrash)
	case ViewAI:
		return m.T(i18n.ViewAI)
	case ViewSettings:
		return m.T(i18n.ToolbarSettings)
	}
	return ""
}

// iconTabs renders the compact icon-only view tabs.
func (m *Model) iconTabs(c vivaui.C) {
	vivaui.Row(c).Gap(2).Items(vivaui.Center).Children(func() {
		for _, v := range AllViews {
			tab := m.viewIcon(c, v, m.view == v).Hit(vivaui.ID(c), m.viewLabel(v))
			if tab.Clicked() {
				next := v
				c.After(func() { m.view = next })
			}
		}
	})
}

func (m *Model) tagFilter(c vivaui.C, width float32) {
	options := append([]string{""}, m.tagNames()...)
	vivaui.Combobox(c, &m.tag, options, func(s string) string {
		if s == "" {
			return m.T(i18n.ToolbarAllTags)
		}
		return s
	}, m.T(i18n.ToolbarFilterTag)).Width(width)
}

func (m *Model) tagNames() []string {
	names := make([]string, 0, len(m.tags))
	for _, t := range m.tags {
		names = append(names, t.Name)
	}
	return names
}

// langSwitch renders the language toggle.
func (m *Model) langSwitch(c vivaui.C) {
	vivaui.Choice(c, &m.lang, i18n.All, func(l i18n.Lang) string { return l.String() })
}
