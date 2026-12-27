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
	m.autoUpdate = true
	m.SetUpdateConfig(update.Config{
		APIURL:       srv.URL + "/releases/latest",
		HTTPClient:   srv.Client(),
		AllowedHosts: []string{"127.0.0.1"},
		Version:      "0.1.0",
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
	m.applyUpdateEvent(updateEvent{stage: updateFound, release: rel})
	if !m.updateOpen || m.updateStage != updateFound || m.updateRelease != rel {
		t.Fatalf("unexpected found state: stage=%v open=%v", m.updateStage, m.updateOpen)
	}
	m.applyUpdateEvent(updateEvent{stage: updateDownloading, progress: 0.42})
	if m.updateStage != updateDownloading || m.updateProgress != 0.42 {
		t.Fatalf("unexpected download state: stage=%v progress=%v", m.updateStage, m.updateProgress)
	}
	m.applyUpdateEvent(updateEvent{stage: updateInstalling})
	if m.updateStage != updateInstalling {
		t.Fatalf("unexpected installing stage %v", m.updateStage)
	}

	m.skipUpdate()
	if got, _ := base.Setting(settings.KeyUpdateSkipped); got != "0.2.0" {
		t.Fatalf("persisted skipped = %q, want 0.2.0", got)
	}
	if m.updateOpen || m.updateStage != updateIdle {
		t.Fatal("dialog should close after skipping")
	}
	// A skipped version is not shown on a later automatic check, but a manual
	// check still reports it.
	m.applyUpdateEvent(updateEvent{stage: updateFound, release: rel})
	if m.updateOpen {
		t.Fatal("skipped version should not prompt automatically")
	}
	m.updateManual = true
	m.applyUpdateEvent(updateEvent{stage: updateFound, release: rel})
	if !m.updateOpen {
		t.Fatal("manual check should still show the skipped version")
	}
}
