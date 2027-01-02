package ui

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/riversoong/matrix/internal/settings"
	"github.com/riversoong/matrix/internal/store"
	"github.com/riversoong/matrix/internal/update"
)

// TestUpdateStartupThrottleAndSilentFailure guards the startup contract: an
// automatic check is throttled and stays silent on failure, while a manual
// check always reports its result.
func TestUpdateStartupThrottleAndSilentFailure(t *testing.T) {
	base, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "offline", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	m := NewModel(base)
	m.autoCheck = true
	m.SetUpdateConfig(update.Config{
		APIURL:       srv.URL + "/releases/latest",
		HTTPClient:   srv.Client(),
		AllowedHosts: []string{"127.0.0.1"},
		Version:      update.CurrentVersion(),
	})

	m.StartUpdateCheck(true)
	ev := <-m.updateEvents
	m.applyUpdateEvent(ev)
	if ev.stage != updateFailed || m.updateOpen || m.updateStage != updateIdle {
		t.Fatalf("startup failure should be silent, got stage=%v open=%v", m.updateStage, m.updateOpen)
	}
	m.StartUpdateCheck(true)
	select {
	case extra := <-m.updateEvents:
		t.Fatalf("startup check was not throttled: %+v", extra)
	default:
	}

	m.StartUpdateCheck(false)
	ev = <-m.updateEvents
	m.applyUpdateEvent(ev)
	if !m.updateOpen || m.updateStage != updateFailed {
		t.Fatalf("manual failure should be shown, got stage=%v open=%v", m.updateStage, m.updateOpen)
	}
}

func TestUpdateEventStateTransitions(t *testing.T) {
	base, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	m := NewModel(base)

	rel := &update.Release{Version: "0.2.0"}
	artifact := "/tmp/matrix-0.2.0.pkg"
	m.autoCheck = true

	// A manual check shows the found dialog.
	m.applyUpdateEvent(updateEvent{stage: updateFound, release: rel, manual: true})
	if !m.updateOpen || m.updateStage != updateFound || m.updateRelease != rel {
		t.Fatalf("unexpected manual found state: stage=%v open=%v", m.updateStage, m.updateOpen)
	}

	// Automatic check/download stages never open a dialog on their own.
	m.updateOpen = false
	m.autoDownload = false
	m.applyUpdateEvent(updateEvent{stage: updateFound, release: rel})
	if m.updateOpen || m.updateStage != updateFound {
		t.Fatal("automatic check should stay silent")
	}
	m.applyUpdateEvent(updateEvent{stage: updateDownloaded, release: rel, artifact: artifact})
	if m.updateOpen || m.updateArtifact != artifact {
		t.Fatal("download completion should stay silent with automatic install off")
	}

	// With tier 3 enabled, a ready installer opens the replacement confirmation.
	m.autoDownload = true
	m.autoInstall = true
	m.applyUpdateEvent(updateEvent{stage: updateDownloaded, release: rel, artifact: artifact})
	if !m.updateOpen || m.updateStage != updateReady {
		t.Fatalf("replacement confirmation missing: stage=%v open=%v", m.updateStage, m.updateOpen)
	}

	m.skipUpdate()
	if got, _ := base.Setting(settings.KeyUpdateSkipped); got != "0.2.0" {
		t.Fatalf("persisted skipped = %q, want 0.2.0", got)
	}
	if m.updateOpen || m.updateStage != updateIdle || m.updateArtifact != "" {
		t.Fatal("dialog and cached artifact should clear after skipping")
	}
	// A skipped version is not shown on an automatic check, but a manual
	// check still reports it.
	m.applyUpdateEvent(updateEvent{stage: updateFound, release: rel})
	if m.updateOpen {
		t.Fatal("skipped version should not prompt automatically")
	}
	m.applyUpdateEvent(updateEvent{stage: updateFound, release: rel, manual: true})
	if !m.updateOpen {
		t.Fatal("manual check should still show the skipped version")
	}

	// An installation failure always surfaces a dialog, even in automatic mode.
	m.updateOpen = false
	m.applyUpdateEvent(updateEvent{stage: updateInstallFailed, err: "swap failed"})
	if !m.updateOpen || m.updateStage != updateFailed {
		t.Fatal("automatic install failure should be shown")
	}
}

func TestUpdateLegacyAutoUpdateKey(t *testing.T) {
	base, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	if err := base.SetSetting(settings.KeyAutoUpdate, "0"); err != nil {
		t.Fatal(err)
	}
	m := NewModel(base)
	if m.autoCheck || !m.autoDownload || !m.autoInstall {
		t.Fatalf("legacy auto_update=0 should disable only check: %+v", m.updateState)
	}
}
