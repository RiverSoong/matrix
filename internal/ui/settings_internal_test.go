package ui

import (
	"testing"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/settings"
	"github.com/riversoong/matrix/internal/store"
)

type settingCountRepo struct {
	store.Repository
	writes int
}

func (r *settingCountRepo) SetSetting(key, value string) error {
	r.writes++
	return r.Repository.SetSetting(key, value)
}

// TestSettingDescriptorsApplyOnlyOnChange guards the snapshot contract: a clean
// repaint must not rewrite settings, and a real change applies exactly once.
func TestSettingDescriptorsApplyOnlyOnChange(t *testing.T) {
	base, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	repo := &settingCountRepo{Repository: base}

	m := NewModel(repo)
	baseline := repo.writes
	m.syncSettings()
	if repo.writes != baseline {
		t.Fatalf("clean sync performed %d writes, want 0", repo.writes-baseline)
	}

	m.lang = i18n.EN
	m.syncSettings()
	if repo.writes != baseline+1 {
		t.Fatalf("language change performed %d writes, want 1", repo.writes-baseline)
	}
	if v, _ := base.Setting(settings.KeyLang); v != "en" {
		t.Fatalf("persisted language = %q, want en", v)
	}
	m.syncSettings()
	if repo.writes != baseline+1 {
		t.Fatalf("second sync performed %d writes, want 0", repo.writes-baseline-1)
	}
}
