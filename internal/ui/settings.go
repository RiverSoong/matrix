package ui

import (
	"fmt"
	"github.com/riversoong/matrix/internal/settings"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/mcp"
	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/update"
	vivaui "github.com/vivaui/viva/ui"
)

// loadSettings restores appearance and MCP preferences from the repository.
func (m *Model) loadSettings() {
	if v, err := m.repo.Setting(i18n.SettingKey); err == nil {
		m.lang = i18n.ParseLang(v)
	}
	if v, err := m.repo.Setting(settings.KeyTheme); err == nil {
		m.themeMode = parseThemeMode(v)
	}
	if v, err := m.repo.Setting(settings.KeyPalette); err == nil {
		m.palette = parsePalette(v)
	}
	m.loadCustomColors()
	m.syncColorDraft()
	if v, err := m.repo.Setting(settings.KeyLayout); err == nil {
		m.layout = parseLayout(v)
	}
	if v, err := m.repo.Setting(settings.KeyLayoutFields); err == nil {
		m.customFields = parseTaskFields(v)
	}
	if v, err := m.repo.Setting(settings.KeyMCPEnabled); err == nil {
		m.mcpEnabled = v == "1"
	}
	if v, err := m.repo.Setting(settings.KeyMCPRemote); err == nil {
		m.mcpRemote = v == "1"
	}
	if v, err := m.repo.Setting(settings.KeyMCPLocalToken); err == nil {
		m.mcpLocalToken = v == "1"
	}
	if v, err := m.repo.Setting(mcp.TokenSettingKey); err == nil {
		m.mcpToken = strings.TrimSpace(v)
	}
	m.mcpTokenDraft = m.mcpToken
	m.loadAIConfig()
	m.aiTimeoutSeconds = ai.LoadTimeoutSeconds(m.repo)
	m.aiTimeoutText = strconv.Itoa(m.aiTimeoutSeconds)
	m.aiContext = ai.LoadContext(m.repo)
	m.aiCtxDraft = m.aiContext
	if v, err := m.repo.Setting(settings.KeyMCPPort); err == nil {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
			m.mcpPort = p
		}
	}
	switch v, _ := m.repo.Setting(settings.KeyListSort); v {
	case "due":
		m.listSort = ListSortDue
	case "added":
		m.listSort = ListSortAdded
	case "completed":
		m.listSort = ListSortCompleted
	}
	if v, _ := m.repo.Setting(settings.KeyListSortDesc); v == "1" {
		m.listSortDesc = true
	}
	m.showCompleted = true // completed tasks show by default until hidden
	if v, _ := m.repo.Setting(settings.KeyListShowCompleted); v == "0" {
		m.showCompleted = false
	}
	// Three independent update tiers, all enabled by default. auto_check falls
	// back to the legacy auto_update key for existing installations.
	m.autoCheck = true
	if v, err := m.repo.Setting(settings.KeyAutoCheck); err == nil && v != "" {
		m.autoCheck = v != "0"
	} else if v, _ := m.repo.Setting(settings.KeyAutoUpdate); v == "0" {
		m.autoCheck = false
	}
	m.autoDownload = true
	if v, _ := m.repo.Setting(settings.KeyAutoDownload); v == "0" {
		m.autoDownload = false
	}
	m.autoInstall = true
	if v, _ := m.repo.Setting(settings.KeyAutoInstall); v == "0" {
		m.autoInstall = false
	}
	m.updateSkipped, _ = m.repo.Setting(settings.KeyUpdateSkipped)
	if v, _ := m.repo.Setting(settings.KeyLastUpdateCheck); v != "" {
		if unix, err := strconv.ParseInt(v, 10, 64); err == nil && unix > 0 {
			m.updateCheckedAt = time.Unix(unix, 0)
		}
	}
	if hint := update.TakePendingHint(); hint != "" {
		m.updateManualMsg = hint
		m.updateOpen = true
		m.updateStage = updateManualStep
	}
	m.captureSettings()
}

func listSortValue(s ListSort) string {
	switch s {
	case ListSortDue:
		return "due"
	case ListSortAdded:
		return "added"
	case ListSortCompleted:
		return "completed"
	default:
		return "default"
	}
}

// sortTasks orders a group of tasks: pending first, completed at the end, then
// by the chosen sort key.
func (m *Model) sortTasks(tasks []model.Task) []model.Task {
	out := append([]model.Task(nil), tasks...)
	desc := m.listSortDesc
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Done != b.Done {
			return !a.Done // completed tasks always sink to the bottom
		}
		switch m.listSort {
		case ListSortDue:
			return compareDate(a.Due, b.Due, desc)
		case ListSortAdded:
			return compareDate(&a.CreatedAt, &b.CreatedAt, desc)
		case ListSortCompleted:
			return compareDate(a.CompletedAt, b.CompletedAt, desc)
		default:
			if a.Quadrant != b.Quadrant {
				if desc {
					return a.Quadrant > b.Quadrant
				}
				return a.Quadrant < b.Quadrant
			}
			if a.Position != b.Position {
				if desc {
					return a.Position > b.Position
				}
				return a.Position < b.Position
			}
			return a.ID < b.ID
		}
	})
	return out
}

// compareDate orders two optional timestamps; missing dates always come last.
func compareDate(a, b *time.Time, desc bool) bool {
	aZero, bZero := a == nil || a.IsZero(), b == nil || b.IsZero()
	if aZero || bZero {
		return !aZero && bZero
	}
	if desc {
		return a.After(*b)
	}
	return a.Before(*b)
}

// SetListSort persists a list sort choice.
func (m *Model) SetListSort(s ListSort) {
	m.listSort = s
	m.persistSetting(settings.KeyListSort, listSortValue(s))
}

// SetListSortDesc persists the sort direction.
func (m *Model) SetListSortDesc(desc bool) {
	m.listSortDesc = desc
	value := "0"
	if desc {
		value = "1"
	}
	m.persistSetting(settings.KeyListSortDesc, value)
}

// SetListShowCompleted persists whether completed tasks appear in the list.
func (m *Model) SetListShowCompleted(show bool) {
	m.showCompleted = show
	value := "0"
	if show {
		value = "1"
	}
	m.persistSetting(settings.KeyListShowCompleted, value)
}

func parseThemeMode(v string) ThemeMode {
	switch v {
	case "light":
		return ThemeLight
	case "dark":
		return ThemeDark
	default:
		return ThemeSystem
	}
}

func themeModeValue(mode ThemeMode) string {
	switch mode {
	case ThemeLight:
		return "light"
	case ThemeDark:
		return "dark"
	default:
		return "system"
	}
}

// ThemeMode reports the current appearance preference.
func (m *Model) ThemeMode() ThemeMode { return m.themeMode }

// SetLayoutMode persists a layout choice.
func (m *Model) SetLayoutMode(mode LayoutMode) {
	m.layout = mode
	m.persistSetting(settings.KeyLayout, layoutValue(mode))
	m.applied.layout = mode
}

// MCPEnabled reports whether the in-app MCP server is turned on.
func (m *Model) MCPEnabled() bool { return m.mcpEnabled }

// defaultMCPPort reads the optional MATRIX_MCP_PORT override, falling back to 8765.
func defaultMCPPort() int {
	if v := os.Getenv("MATRIX_MCP_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return 8765
}

// MCPLANEndpoint is one LAN address of the in-app MCP server, tagged with its
// network interface so virtual/VPN addresses are distinguishable from Wi-Fi
// or Ethernet.
type MCPLANEndpoint struct {
	Interface string
	URL       string
}

// MCPLANEndpoints lists every non-loopback IPv4 address the server listens on
// when remote access is enabled. Showing all of them avoids guessing which of
// several machine addresses the user's Agent can reach.
func (m *Model) MCPLANEndpoints() []MCPLANEndpoint {
	if !m.mcpRemote {
		return nil
	}
	var out []MCPLANEndpoint
	for _, a := range lanIPv4Addrs() {
		out = append(out, MCPLANEndpoint{
			Interface: a.iface,
			URL:       fmt.Sprintf("http://%s:%d/mcp", a.ip, m.mcpPort),
		})
	}
	return out
}

// MCPToken returns the current Bearer token (empty until local or LAN access
// requires authentication).
func (m *Model) MCPToken() string { return m.mcpToken }

func (m *Model) mcpListenAddr() string {
	if m.mcpRemote {
		return fmt.Sprintf("0.0.0.0:%d", m.mcpPort)
	}
	return fmt.Sprintf("127.0.0.1:%d", m.mcpPort)
}

// mcpRuntimeKey captures the effective listener and authentication settings,
// so syncSettings restarts the server only when its behavior actually changes.
func (m *Model) mcpRuntimeKey() string {
	if !m.mcpEnabled {
		return ""
	}
	token := m.mcpToken
	if !m.mcpRemote && !m.mcpLocalToken {
		token = ""
	}
	return m.mcpListenAddr() + "|" + boolSettingValue(m.mcpLocalToken) + "|" + token
}

// SetMCPEnabled persists and applies the MCP server switch.
func (m *Model) SetMCPEnabled(enabled bool) error {
	m.mcpEnabled = enabled
	m.applied.mcpEnabled = enabled
	value := "0"
	if enabled {
		value = "1"
	}
	return m.repo.SetSetting(settings.KeyMCPEnabled, value)
}

// SetMCPRemote persists the LAN-access switch.
func (m *Model) SetMCPRemote(enabled bool) {
	m.mcpRemote = enabled
	m.applied.mcpRemote = enabled
	m.persistSetting(settings.KeyMCPRemote, boolSettingValue(enabled))
}

// SetMCPLocalToken persists whether local (loopback) requests need a Bearer token.
func (m *Model) SetMCPLocalToken(require bool) {
	m.mcpLocalToken = require
	m.applied.mcpLocalToken = require
	m.persistSetting(settings.KeyMCPLocalToken, boolSettingValue(require))
}

// SetMCPToken persists the Bearer token used for MCP HTTP requests.
func (m *Model) SetMCPToken(token string) {
	m.mcpToken = token
	m.mcpTokenDraft = token
	m.applied.mcpToken = token
	m.persistSetting(mcp.TokenSettingKey, token)
}

// RegenerateMCPToken replaces the persisted Bearer token with a random one.
func (m *Model) RegenerateMCPToken() error {
	token, err := mcp.GenerateToken()
	if err != nil {
		return err
	}
	m.SetMCPToken(token)
	return nil
}

type lanIPv4Address struct {
	iface string
	ip    string
}

// lanIPv4Addrs enumerates every assigned, up, non-loopback IPv4 address in
// interface order, deduplicated by IP. Interfaces are included so the user can
// tell a physical NIC from VPN or container bridges.
func lanIPv4Addrs() []lanIPv4Address {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []lanIPv4Address
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
				continue
			}
			s := ip.String()
			if seen[s] {
				continue
			}
			seen[s] = true
			out = append(out, lanIPv4Address{iface: iface.Name, ip: s})
		}
	}
	return out
}

// themeLabel returns the localized option label of a theme mode.
func (m *Model) themeLabel(mode ThemeMode) string {
	switch mode {
	case ThemeLight:
		return m.T(i18n.ThemeLight)
	case ThemeDark:
		return m.T(i18n.ThemeDark)
	default:
		return m.T(i18n.ThemeSystem)
	}
}

// appliedSettings snapshots the values last applied to the repository and
// host. Viva bound controls mutate Model fields directly during paint, so
// settingDescriptors compare live state against this snapshot to detect real
// changes without invoking side effects on every repaint.
type appliedSettings struct {
	lang          i18n.Lang
	theme         ThemeMode
	palette       Palette
	layout        LayoutMode
	mcpEnabled    bool
	mcpRemote     bool
	mcpLocalToken bool
	mcpToken      string
	mcpConfig     string
	listSort      ListSort
	listSortDesc  bool
	showCompleted bool
	autoCheck     bool
	autoDownload  bool
	autoInstall   bool
}

// captureSettings records the current state as already applied; called after
// loadSettings so the first paint does not re-apply it.
func (m *Model) captureSettings() {
	m.applied = appliedSettings{
		lang:          m.lang,
		theme:         m.themeMode,
		palette:       m.palette,
		layout:        m.layout,
		mcpEnabled:    m.mcpEnabled,
		mcpRemote:     m.mcpRemote,
		mcpLocalToken: m.mcpLocalToken,
		mcpToken:      m.mcpToken,
		mcpConfig:     m.mcpRuntimeKey(),
		listSort:      m.listSort,
		listSortDesc:  m.listSortDesc,
		showCompleted: m.showCompleted,
		autoCheck:     m.autoCheck,
		autoDownload:  m.autoDownload,
		autoInstall:   m.autoInstall,
	}
}

type settingDescriptor struct {
	changed func(*Model) bool
	apply   func(*Model)
}

// settingDescriptors declares each setting's change condition and side effects
// in application order. Adding a setting means adding one descriptor here plus
// its snapshot field, rather than another branch in syncSettings.
var settingDescriptors = []settingDescriptor{
	{
		changed: func(m *Model) bool { return m.lang != m.applied.lang },
		apply: func(m *Model) {
			m.persistSetting(i18n.SettingKey, m.lang.Code())
			m.applied.lang = m.lang
		},
	},
	{
		changed: func(m *Model) bool { return m.themeMode != m.applied.theme },
		apply: func(m *Model) {
			m.applied.theme = m.themeMode
			m.persistSetting(settings.KeyTheme, themeModeValue(m.themeMode))
			if m.onThemeChange != nil {
				m.onThemeChange(m.themeMode)
			}
		},
	},
	{
		changed: func(m *Model) bool { return m.palette != m.applied.palette },
		apply:   func(m *Model) { m.SetPalette(m.palette) },
	},
	{
		changed: func(m *Model) bool { return m.layout != m.applied.layout },
		apply:   func(m *Model) { m.SetLayoutMode(m.layout) },
	},
	{
		changed: func(m *Model) bool { return m.mcpEnabled != m.applied.mcpEnabled },
		apply: func(m *Model) {
			if err := m.SetMCPEnabled(m.mcpEnabled); err != nil {
				m.toaster.Show(m.T(i18n.SettingsMCPError), err.Error(), vivaui.ToastWarning)
			}
		},
	},
	{
		changed: func(m *Model) bool { return m.mcpRemote != m.applied.mcpRemote },
		apply:   func(m *Model) { m.SetMCPRemote(m.mcpRemote) },
	},
	{
		changed: func(m *Model) bool { return m.mcpLocalToken != m.applied.mcpLocalToken },
		apply:   func(m *Model) { m.SetMCPLocalToken(m.mcpLocalToken) },
	},
	{
		changed: func(m *Model) bool {
			return m.mcpTokenDraft != m.applied.mcpToken || ((m.mcpRemote || m.mcpLocalToken) && m.mcpToken == "")
		},
		apply: func(m *Model) {
			token := strings.TrimSpace(m.mcpTokenDraft)
			if token == "" && (m.mcpRemote || m.mcpLocalToken) {
				if generated, err := mcp.GenerateToken(); err == nil {
					token = generated
				}
			}
			m.SetMCPToken(token)
		},
	},
	{
		changed: func(m *Model) bool { return m.mcpRuntimeKey() != m.applied.mcpConfig },
		apply: func(m *Model) {
			if m.onMCPApply != nil {
				if err := m.onMCPApply(); err != nil {
					m.toaster.Show(m.T(i18n.SettingsMCPError), err.Error(), vivaui.ToastWarning)
					m.mcpError = err.Error()
					m.mcpEnabled = false
					m.applied.mcpEnabled = false
					m.persistSetting(settings.KeyMCPEnabled, "0")
				} else {
					m.mcpError = ""
				}
			}
			m.applied.mcpConfig = m.mcpRuntimeKey()
		},
	},
	{
		changed: func(m *Model) bool { return m.listSort != m.applied.listSort },
		apply: func(m *Model) {
			m.SetListSort(m.listSort)
			m.applied.listSort = m.listSort
		},
	},
	{
		changed: func(m *Model) bool { return m.listSortDesc != m.applied.listSortDesc },
		apply: func(m *Model) {
			m.SetListSortDesc(m.listSortDesc)
			m.applied.listSortDesc = m.listSortDesc
		},
	},
	{
		changed: func(m *Model) bool { return m.showCompleted != m.applied.showCompleted },
		apply: func(m *Model) {
			m.SetListShowCompleted(m.showCompleted)
			m.applied.showCompleted = m.showCompleted
		},
	},
	{
		changed: func(m *Model) bool { return m.autoCheck != m.applied.autoCheck },
		apply: func(m *Model) {
			m.persistSetting(settings.KeyAutoCheck, boolSettingValue(m.autoCheck))
			m.applied.autoCheck = m.autoCheck
		},
	},
	{
		changed: func(m *Model) bool { return m.autoDownload != m.applied.autoDownload },
		apply: func(m *Model) {
			m.persistSetting(settings.KeyAutoDownload, boolSettingValue(m.autoDownload))
			m.applied.autoDownload = m.autoDownload
		},
	},
	{
		changed: func(m *Model) bool { return m.autoInstall != m.applied.autoInstall },
		apply: func(m *Model) {
			m.persistSetting(settings.KeyAutoInstall, boolSettingValue(m.autoInstall))
			m.applied.autoInstall = m.autoInstall
		},
	},
}

func boolSettingValue(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

// syncSettings applies appearance and MCP switch changes made by bound
// controls during the previous paint.
func (m *Model) syncSettings() {
	for _, d := range settingDescriptors {
		if d.changed(m) {
			d.apply(m)
		}
	}
	m.applyCustomColors(false)
	m.syncAI()
}

// SetTree gives the model the page's identity tree for hover scope checks.
