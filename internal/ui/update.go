package ui

import (
	"context"
	"errors"
	"log"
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

// StartUpdateCheck queries the latest release in the background. A startup
// (automatic) check is throttled and completely silent; a manual check always
// opens a dialog with the result.
func (m *Model) StartUpdateCheck(startup bool) {
	manual := !startup
	if startup {
		if !m.autoCheck || time.Since(m.updateCheckedAt) < updateCheckInterval {
			return
		}
	} else {
		m.updateOpen = true
		m.updateStage = updateChecking
		m.updateError = ""
		m.updateManualMsg = ""
		m.updateProgress = 0
	}

	cfg := m.updateCfg
	if cfg.Version == "" {
		cfg.Version = update.CurrentVersion()
	}
	events, inv := m.updateEvents, m.updateInv
	go func() {
		rel, err := update.Check(context.Background(), cfg)
		ev := updateEvent{stage: updateFound, release: rel, manual: manual}
		switch {
		case err != nil:
			if !manual {
				log.Printf("update: automatic check failed: %v", err)
			}
			ev.stage, ev.err = updateFailed, err.Error()
		case rel == nil:
			ev.stage = updateUpToDate
		}
		sendUpdateEvent(events, inv, ev)
	}()
}

// startUpdateDownload downloads and verifies the installer for rel. Manual
// downloads show progress and install immediately; automatic downloads are
// silent and publish updateDownloaded so only replacement asks for confirmation.
func (m *Model) startUpdateDownload(rel *update.Release, manual bool) {
	if rel == nil {
		return
	}
	events, inv := m.updateEvents, m.updateInv
	if manual {
		m.updateStage = updateDownloading
		m.updateOpen = true
		m.updateProgress = 0
		m.updateError = ""
	}
	go func() {
		fail := func(err error) {
			if !manual {
				log.Printf("update: automatic download failed: %v", err)
			}
			sendUpdateEvent(events, inv, updateEvent{stage: updateFailed, err: err.Error(), manual: manual})
		}
		cacheDir, err := updateCacheDir()
		if err != nil {
			fail(err)
			return
		}
		artifact, err := update.CachedArtifact(rel, cacheDir)
		if err != nil {
			fail(err)
			return
		}
		if artifact == "" {
			artifact, err = update.Download(context.Background(), rel, cacheDir, func(done, total int64) {
				if manual && total > 0 {
					sendUpdateEvent(events, inv, updateEvent{
						stage:    updateDownloading,
						progress: float32(done) / float32(total),
						manual:   true,
					})
				}
			})
			if err != nil {
				fail(err)
				return
			}
		}
		sendUpdateEvent(events, inv, updateEvent{
			stage:    updateDownloaded,
			release:  rel,
			artifact: artifact,
			manual:   manual,
		})
	}()
}

// startUpdateInstall replaces the running application with a verified artifact
// and quits so the detached helper can swap files. Failures always surface a
// dialog because the user enabled automatic updates or clicked Install now.
func (m *Model) startUpdateInstall(rel *update.Release, artifact string, manual bool) {
	if rel == nil || artifact == "" {
		return
	}
	if manual {
		m.updateStage = updateInstalling
		m.updateOpen = true
	}
	events, inv, quit := m.updateEvents, m.updateInv, m.updateQuit
	go func() {
		installErr := update.Install(update.InstallOptions{Artifact: artifact, Release: rel}, func() {
			if quit != nil {
				quit()
			}
		})
		if installErr != nil {
			hint := ""
			if errors.Is(installErr, update.ErrManagedExternally) || errors.Is(installErr, update.ErrNotWritable) {
				hint = installErr.Error()
			}
			sendUpdateEvent(events, inv, updateEvent{
				stage:     updateInstallFailed,
				err:       installErr.Error(),
				manualMsg: hint,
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
		if !ev.manual {
			return
		}
		m.updateStage = ev.stage
		m.updateProgress = ev.progress
		m.updateOpen = true
	case updateFound:
		m.recordUpdateCheck()
		if ev.release == nil {
			return
		}
		if ev.release.Version == m.updateSkipped && !ev.manual {
			return
		}
		m.updateRelease = ev.release
		if ev.manual {
			m.updateStage = updateFound
			m.updateOpen = true
			return
		}
		// Silent automatic chain: tier 2 requires tier 1.
		if m.autoCheck && m.autoDownload {
			m.startUpdateDownload(ev.release, false)
		}
	case updateDownloaded:
		m.updateRelease = ev.release
		m.updateArtifact = ev.artifact
		if ev.manual {
			m.startUpdateInstall(ev.release, ev.artifact, true)
			return
		}
		// Tier 3 is the only dialog in the automatic flow: confirm replacement.
		if m.autoCheck && m.autoDownload && m.autoInstall &&
			ev.release != nil && ev.release.Version != m.updateSkipped {
			m.updateStage = updateReady
			m.updateOpen = true
		}
	case updateInstallFailed:
		m.updateStage = updateFailed
		m.updateError = ev.err
		m.updateManualMsg = ev.manualMsg
		m.updateOpen = true
	case updateFailed:
		// Throttle automatic checks even when offline or the endpoint fails.
		m.recordUpdateCheck()
		if ev.manual {
			m.updateStage = updateFailed
			m.updateError = ev.err
			m.updateManualMsg = ev.manualMsg
			m.updateOpen = true
		}
	case updateUpToDate:
		m.recordUpdateCheck()
		if ev.manual {
			m.updateStage = updateUpToDate
			m.updateOpen = true
		}
	case updateManualStep:
		m.updateManualMsg = ev.manualMsg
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
	m.updateArtifact = ""
	m.updateOpen = false
	m.updateStage = updateIdle
}

// updateDialog renders only the stages that need user attention: manual check
// results, the replacement confirmation, manual step hints and failures.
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
	case updateChecking, updateDownloading, updateInstalling:
		spec.NoClose = true
		return m.updateDialogTitle(), spec
	case updateFound, updateReady:
		spec.Width = 480
		if m.updateStage == updateReady {
			return m.T(i18n.SettingsUpdateReady), spec
		}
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
		case updateFound, updateReady:
			if rel := m.updateRelease; rel != nil {
				vivaui.Text(c, m.T(i18n.SettingsUpdateCurrent)+" "+update.CurrentVersion()+" → "+rel.Version).Bold()
				if notes := compactReleaseNotes(rel.Notes); notes != "" {
					vivaui.Text(c, m.T(i18n.SettingsUpdateNotes)).Bold().Muted()
					vivaui.Wrap(c, notes).MaxLines(6)
				}
			}
			if m.updateStage == updateReady {
				vivaui.Text(c, m.T(i18n.SettingsUpdateReadyBody)).Muted().MaxLines(2)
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
			m.startUpdateDownload(m.updateRelease, true)
		}
	case updateReady:
		if vivaui.Button(c, m.T(i18n.SettingsUpdateSkip)).Ghost().Clicked() {
			m.skipUpdate()
		}
		if vivaui.Button(c, m.T(i18n.SettingsUpdateLater)).Outline().Clicked() {
			m.updateOpen = false
		}
		if vivaui.Button(c, m.T(i18n.SettingsUpdateInstallNow)).Clicked() {
			rel, artifact := m.updateRelease, m.updateArtifact
			m.updateOpen = false
			m.startUpdateInstall(rel, artifact, false)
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
