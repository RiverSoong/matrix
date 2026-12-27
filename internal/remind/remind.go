// Package remind delivers due-date reminders and expires trashed tasks for the
// Eisenhower Matrix. It runs beside the UI: a ticker wakes it, it asks the
// repository for tasks whose reminder time has arrived and posts a native
// notification for each one, and it purges trash older than store.TrashRetention.
package remind

import (
	"log"
	"time"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/store"
	"github.com/vivaui/viva/app"
)

// interval is how often the scheduler checks for due reminders.
const interval = 30 * time.Second

// Scheduler polls the repository and posts notifications. The zero value is not
// usable; call New.
type Scheduler struct {
	repo store.Repository
}

// New builds a scheduler over repo.
func New(repo store.Repository) *Scheduler {
	return &Scheduler{repo: repo}
}

// Run polls until the process exits; it returns when stop is closed. The loop
// is cheap: one indexed query per tick, and nothing is drawn when idle.
func (s *Scheduler) Run(stop <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		s.tick(time.Now())
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
	}
}

// tick delivers one batch of due reminders and clears expired trash.
func (s *Scheduler) tick(now time.Time) {
	if _, err := s.repo.PurgeTrashBefore(now.Add(-store.TrashRetention)); err != nil {
		log.Printf("remind: purge expired trash: %v", err)
	}
	// ClaimDue marks the batch reminded in the same transaction as the query,
	// so a second process polling concurrently will not send duplicates.
	tasks, err := s.repo.ClaimDue(now)
	if err != nil {
		log.Printf("remind: claim due tasks: %v", err)
		return
	}
	title := s.notificationTitle()
	for _, t := range tasks {
		if err := app.SendNotification(app.Notification{
			Title: title,
			Body:  t.Title,
		}); err != nil {
			log.Printf("remind: send notification for %q: %v", t.Title, err)
		}
	}
}

// notificationTitle follows the language persisted by the UI, falling back to
// Simplified Chinese when unset.
func (s *Scheduler) notificationTitle() string {
	lang := i18n.ZH
	if v, err := s.repo.Setting(i18n.SettingKey); err == nil {
		lang = i18n.ParseLang(v)
	}
	return i18n.T(lang, i18n.ToastReminderTitle)
}
