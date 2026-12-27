// Package settings is the single registry of keys stored in the SQLite
// settings table. Packages that own a setting re-export the relevant key as an
// alias so callers keep a domain-specific name while values stay centralized.
package settings

const (
	KeyLang              = "lang"
	KeyTheme             = "theme"
	KeyPalette           = "palette"
	KeyQuadrantColors    = "quadrant_colors"
	KeyLayout            = "layout"
	KeyLayoutFields      = "layout_fields"
	KeyListSort          = "list_sort"
	KeyListSortDesc      = "list_sort_desc"
	KeyListShowCompleted = "list_show_completed"
	KeyMCPEnabled        = "mcp_enabled"
	KeyMCPRemote         = "mcp_remote"
	KeyMCPPort           = "mcp_port"
	KeyMCPToken          = "mcp_token"
	KeyAIEnabled         = "ai_enabled"
	KeyAIProfiles        = "ai_profiles"
	KeyAIActiveProfile   = "ai_active_profile"
	KeyAITimeoutSeconds  = "ai_timeout_seconds"
	KeyAIContext         = "ai_context"
	KeyAutoUpdate        = "auto_update"
	KeyLastUpdateCheck   = "last_update_check"
	KeyUpdateSkipped     = "update_skipped"
)
