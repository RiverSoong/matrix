package remind

import (
	"testing"
	"time"

	"github.com/riversoong/matrix/internal/i18n"
	"github.com/riversoong/matrix/internal/model"
	"github.com/riversoong/matrix/internal/store"
)

func openRepo(t *testing.T) store.Repository {
	t.Helper()
	repo, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	return repo
}

func TestTickMarksRemindedTasks(t *testing.T) {
	repo := openRepo(t)
	due := time.Now().Add(-time.Minute)
	task := model.Task{Title: "写周报", Quadrant: model.Q1, RemindAt: &due}
	if err := repo.Create(&task); err != nil {
		t.Fatal(err)
	}
	s := New(repo)

	// A task whose reminder has arrived is delivered once and flagged.
	tasks, err := repo.Due(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("due tasks = %d, want 1", len(tasks))
	}
	s.tick(time.Now())
	tasks, err = repo.Due(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("due tasks after a tick = %d, want 0", len(tasks))
	}
	got, err := repo.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Reminded {
		t.Fatal("the task was not flagged as reminded")
	}
}

func TestTickIgnoresFutureAndPlainTasks(t *testing.T) {
	repo := openRepo(t)
	later := time.Now().Add(time.Hour)
	plain := model.Task{Title: "买牛奶", Quadrant: model.Q2}
	if err := repo.Create(&plain); err != nil {
		t.Fatal(err)
	}
	future := model.Task{Title: "开会", Quadrant: model.Q2, RemindAt: &later}
	if err := repo.Create(&future); err != nil {
		t.Fatal(err)
	}
	s := New(repo)

	s.tick(time.Now())
	tasks, err := repo.Due(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("unexpected due tasks: %d", len(tasks))
	}
	got, err := repo.Get(plain.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Reminded {
		t.Fatal("a task without a reminder was flagged")
	}
}

func TestRunStopsOnClose(t *testing.T) {
	repo := openRepo(t)
	s := New(repo)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		s.Run(stop)
		close(done)
	}()
	close(stop)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after stop closed")
	}
}

func TestNotificationTitleFollowsLanguage(t *testing.T) {
	repo := openRepo(t)
	s := New(repo)
	if got := s.notificationTitle(); got != i18n.T(i18n.ZH, i18n.ToastReminderTitle) {
		t.Fatalf("default notification title = %q, want Chinese", got)
	}
	if err := repo.SetSetting(i18n.SettingKey, "en"); err != nil {
		t.Fatal(err)
	}
	if got := s.notificationTitle(); got != i18n.T(i18n.EN, i18n.ToastReminderTitle) {
		t.Fatalf("English notification title = %q, want %q", got, i18n.T(i18n.EN, i18n.ToastReminderTitle))
	}
}
