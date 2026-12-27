package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/settings"
	"github.com/riversoong/matrix/internal/update"
	"github.com/vivaui/viva/app"
	vivaui "github.com/vivaui/viva/ui"
)

// updateCheckInterval throttles automatic checks so launching the app several
// times a day does not hit the GitHub API on every start.
const updateCheckInterval = 6 * time.Hour

// SetUpdateConfig overrides the update discovery endpoint. It is used by tests
// and by deployments that mirror releases on another HTTPS host.
func (m *Model) SetUpdateConfig(cfg update.Config) { m.updateCfg = cfg }

// StartUpdateCheck queries the latest release in the background and opens the
// update dialog with the result. Automatic checks are throttled and stay silent
// on failure or when up to date; a manual check always reports its result.
func (m *Model) StartUpdateCheck(startup bool) {
	if startup && (!m.autoUpdate || time.Since(m.updateCheckedAt) < updateCheckInterval) {
		return
	}
	m.updateOpen = true
	m.updateManual = !startup
	m.updateStage = updateChecking
	m.updateError = ""
	m.updateManualMsg = ""
	m.updateProgress = 0

	cfg := m.updateCfg
	if cfg.Version == "" {
		cfg.Version = update.CurrentVersion()
	}
	events, inv := m.updateEvents, m.updateInv
	go func() {
		rel, err := update.Check(context.Background(), cfg)
		ev := updateEvent{stage: updateFound, release: rel}
		switch {
		case err != nil:
			ev.stage, ev.err = updateFailed, err.Error()
		case rel == nil:
			ev.stage = updateUpToDate
		}
		sendUpdateEvent(events, inv, ev)
	}()
}

// startUpdateDownload downloads the verified archive and installs it in the
// background, then asks the host to quit so the detached helper can swap files.
func (m *Model) startUpdateDownload() {
	rel := m.updateRelease
	if rel == nil {
		return
	}
	m.updateStage = updateDownloading
	m.updateProgress = 0
	m.updateError = ""
	events, inv, quit := m.updateEvents, m.updateInv, m.updateQuit
	go func() {
		cacheDir, err := updateCacheDir()
		if err != nil {
			sendUpdateEvent(events, inv, updateEvent{stage: updateFailed, err: err.Error()})
			return
		}
		artifact, err := update.Download(context.Background(), rel, cacheDir, func(done, total int64) {
			if total > 0 {
				sendUpdateEvent(events, inv, updateEvent{
					stage:    updateDownloading,
					progress: float32(done) / float32(total),
				})
			}
		})
		if err != nil {
			sendUpdateEvent(events, inv, updateEvent{stage: updateFailed, err: err.Error()})
			return
		}
		sendUpdateEvent(events, inv, updateEvent{stage: updateInstalling})
		installErr := update.Install(update.InstallOptions{Artifact: artifact, Release: rel}, func() {
			if quit != nil {
				quit()
			}
		})
		if installErr != nil {
			manual := ""
			if errors.Is(installErr, update.ErrManagedExternally) || errors.Is(installErr, update.ErrNotWritable) {
				manual = installErr.Error()
			}
			sendUpdateEvent(events, inv, updateEvent{
				stage:  updateFailed,
				err:    installErr.Error(),
				manual: manual,
			})
		}
	}()
}

func updateCacheDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".rskit", "matrix", "updates"), nil
}

// sendUpdateEvent publishes an event without blocking the worker. Progress can
// arrive faster than paints, so the oldest queued event is dropped if full;
// channel capacity keeps state transitions from being lost in practice.
func sendUpdateEvent(events chan updateEvent, inv *app.Invalidator, ev updateEvent) {
	if events != nil {
		select {
		case events <- ev:
		default:
			select {
			case <-events:
			default:
			}
			select {
			case events <- ev:
			default:
			}
		}
	}
	if inv != nil {
		inv.Invalidate()
	}
}

// pollUpdate drains background update events on the UI thread.
func (m *Model) pollUpdate() {
	if m.updateEvents == nil {
		return
	}
	for {
		select {
		case ev := <-m.updateEvents:
			m.applyUpdateEvent(ev)
		default:
			return
		}
	}
}

func (m *Model) applyUpdateEvent(ev updateEvent) {
	switch ev.stage {
	case updateChecking, updateDownloading, updateInstalling:
		m.updateStage = ev.stage
		m.updateProgress = ev.progress
		m.updateOpen = true
	case updateFound:
		m.recordUpdateCheck()
		if ev.release == nil {
			return
		}
		if ev.release.Version == m.updateSkipped && !m.updateManual {
			m.updateOpen = false
			m.updateStage = updateIdle
			return
		}
		m.updateRelease = ev.release
		m.updateStage = updateFound
		m.updateOpen = true
	case updateUpToDate:
		m.recordUpdateCheck()
		if m.updateManual {
			m.updateStage = updateUpToDate
			m.updateOpen = true
		} else {
			m.updateOpen = false
			m.updateStage = updateIdle
		}
	case updateFailed:
		if m.updateManual || m.updateStage == updateDownloading || m.updateStage == updateInstalling {
			m.updateStage = updateFailed
			m.updateError = ev.err
			m.updateManualMsg = ev.manual
			m.updateOpen = true
		} else {
			m.updateOpen = false
			m.updateStage = updateIdle
		}
	case updateManualStep:
		m.updateManualMsg = ev.manual
		m.updateStage = updateManualStep
		m.updateOpen = true
	}
}

func (m *Model) recordUpdateCheck() {
	m.updateCheckedAt = time.Now()
	_ = m.repo.SetSetting(settings.KeyLastUpdateCheck, strconv.FormatInt(m.updateCheckedAt.Unix(), 10))
}

func (m *Model) skipUpdate() {
	if m.updateRelease != nil {
		m.updateSkipped = m.updateRelease.Version
		m.persistSetting(settings.KeyUpdateSkipped, m.updateSkipped)
	}
	m.updateOpen = false
	m.updateStage = updateIdle
}

// updateDialog shows the startup check, download progress, install prompt and
// any manual instruction the platform requires.
func (m *Model) updateDialog(c vivaui.C) {
	if !m.updateOpen {
		return
	}
	title, spec := m.updateDialogMeta()
	vivaui.ModalWith(c, &m.updateOpen, title, spec, func() {
		m.updateDialogBody(c)
	}, func() {
		m.updateDialogFooter(c)
	})
}

func (m *Model) updateDialogMeta() (string, vivaui.ModalSpec) {
	var spec vivaui.ModalSpec
	switch m.updateStage {
	case updateChecking:
		spec.NoClose = true
		return m.T(i18n.SettingsUpdateChecking), spec
	case updateDownloading:
		spec.NoClose = true
		return m.T(i18n.SettingsUpdateDownloading), spec
	case updateInstalling:
		spec.NoClose = true
		return m.T(i18n.SettingsUpdateInstalling), spec
	case updateFound:
		spec.Width = 480
		return m.T(i18n.SettingsUpdateAvailable), spec
	case updateUpToDate:
		return m.T(i18n.SettingsUpdateUpToDate), spec
	case updateManualStep:
		spec.Width = 520
		return m.T(i18n.SettingsUpdateManualHint), spec
	default:
		spec.Width = 500
		return m.T(i18n.SettingsUpdateError), spec
	}
}

func (m *Model) updateDialogBody(c vivaui.C) {
	vivaui.Column(c).FillWidth().Gap(8).Children(func() {
		switch m.updateStage {
		case updateChecking, updateDownloading, updateInstalling:
			vivaui.Row(c).Gap(10).Items(vivaui.Center).Children(func() {
				vivaui.Spinner(c)
				vivaui.Text(c, m.updateDialogTitle()).Bold()
			})
			if m.updateStage == updateDownloading {
				vivaui.Progress(c, m.updateProgress)
			}
			if m.updateStage == updateInstalling {
				vivaui.Text(c, m.T(i18n.SettingsUpdateQuarantineHint)).Muted()
			}
		case updateFound:
			if rel := m.updateRelease; rel != nil {
				vivaui.Text(c, m.T(i18n.SettingsUpdateCurrent)+" "+update.CurrentVersion()+" → "+rel.Version).Bold()
				if notes := compactReleaseNotes(rel.Notes); notes != "" {
					vivaui.Text(c, m.T(i18n.SettingsUpdateNotes)).Bold().Muted()
					vivaui.Wrap(c, notes).MaxLines(6)
				}
			}
			m.updateQuarantineNote(c)
			if m.updateManualMsg != "" {
				vivaui.Wrap(c, m.updateManualMsg).Color(dangerTextColor())
			}
		case updateUpToDate:
			vivaui.Text(c, m.T(i18n.SettingsUpdateUpToDate)+" ("+update.CurrentVersion()+")")
		case updateManualStep:
			if m.updateManualMsg != "" {
				vivaui.Wrap(c, m.updateManualMsg)
			}
			m.updateQuarantineNote(c)
		default:
			vivaui.Wrap(c, m.updateError)
			if m.updateManualMsg != "" {
				vivaui.Text(c, m.T(i18n.SettingsUpdateManualHint)).Bold()
				vivaui.Wrap(c, m.updateManualMsg).Color(dangerTextColor())
			}
			m.updateQuarantineNote(c)
		}
	})
}

func (m *Model) updateDialogTitle() string {
	switch m.updateStage {
	case updateChecking:
		return m.T(i18n.SettingsUpdateChecking)
	case updateDownloading:
		return m.T(i18n.SettingsUpdateDownloading)
	case updateInstalling:
		return m.T(i18n.SettingsUpdateInstalling)
	default:
		return ""
	}
}

// updateQuarantineNote gives macOS users the exact fallback command before they
// run into Gatekeeper's "app cannot be opened" warning.
func (m *Model) updateQuarantineNote(c vivaui.C) {
	hint := update.InstallHint()
	if hint == "" {
		return
	}
	vivaui.Text(c, m.T(i18n.SettingsUpdateQuarantineHint)).Muted()
	vivaui.Wrap(c, hint).Muted()
}

func (m *Model) updateDialogFooter(c vivaui.C) {
	switch m.updateStage {
	case updateChecking, updateDownloading, updateInstalling:
		return
	case updateFound:
		if vivaui.Button(c, m.T(i18n.SettingsUpdateSkip)).Ghost().Clicked() {
			m.skipUpdate()
		}
		if vivaui.Button(c, m.T(i18n.SettingsUpdateLater)).Outline().Clicked() {
			m.updateOpen = false
		}
		if vivaui.Button(c, m.T(i18n.SettingsUpdateDownload)).Clicked() {
			m.startUpdateDownload()
		}
	case updateUpToDate:
		if vivaui.Button(c, m.T(i18n.EditorCancel)).Clicked() {
			m.updateOpen = false
		}
	default:
		if vivaui.Button(c, m.T(i18n.EditorCancel)).Clicked() {
			m.updateOpen = false
		}
	}
}

func compactReleaseNotes(notes string) string {
	notes = strings.TrimSpace(notes)
	if len(notes) > 360 {
		notes = strings.TrimSpace(notes[:360]) + "…"
	}
	return notes
}
