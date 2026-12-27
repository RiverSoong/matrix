package settings_test

import (
	"testing"

	"github.com/riversoong/matrix/internal/ai"
	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/mcp"
	"github.com/riversoong/matrix/internal/settings"
)

// TestSettingKeysUniqueAndAliases catch accidental key collisions and drift
// between the central registry and the domain-specific aliases.
func TestSettingKeysUniqueAndAliases(t *testing.T) {
	keys := []string{
		settings.KeyLang,
		settings.KeyTheme,
		settings.KeyPalette,
		settings.KeyQuadrantColors,
		settings.KeyLayout,
		settings.KeyLayoutFields,
		settings.KeyListSort,
		settings.KeyListSortDesc,
		settings.KeyListShowCompleted,
		settings.KeyMCPEnabled,
		settings.KeyMCPRemote,
		settings.KeyMCPPort,
		settings.KeyMCPToken,
		settings.KeyAIEnabled,
		settings.KeyAIProfiles,
		settings.KeyAIActiveProfile,
		settings.KeyAITimeoutSeconds,
		settings.KeyAIContext,
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if k == "" {
			t.Fatal("empty setting key")
		}
		if seen[k] {
			t.Fatalf("duplicate setting key %q", k)
		}
		seen[k] = true
	}
	for _, alias := range []struct{ name, got, want string }{
		{"i18n.SettingKey", i18n.SettingKey, settings.KeyLang},
		{"mcp.TokenSettingKey", mcp.TokenSettingKey, settings.KeyMCPToken},
		{"ai.KeyEnabled", ai.KeyEnabled, settings.KeyAIEnabled},
		{"ai.KeyProfiles", ai.KeyProfiles, settings.KeyAIProfiles},
		{"ai.KeyActiveProfile", ai.KeyActiveProfile, settings.KeyAIActiveProfile},
		{"ai.KeyTimeout", ai.KeyTimeout, settings.KeyAITimeoutSeconds},
		{"ai.KeyContext", ai.KeyContext, settings.KeyAIContext},
	} {
		if alias.got != alias.want {
			t.Errorf("%s = %q, want %q", alias.name, alias.got, alias.want)
		}
	}
}
