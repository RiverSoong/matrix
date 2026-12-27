package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/riversoong/matrix/internal/model"
)

func openMem(t *testing.T) *SQLite {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestCreateGetList(t *testing.T) {
	s := openMem(t)
	task := model.Task{Title: "Write report", Quadrant: model.Q1, Notes: "quarterly"}
	if err := s.Create(&task); err != nil {
		t.Fatal(err)
	}
	if task.ID == 0 {
		t.Fatal("Create did not assign an id")
	}
	got, err := s.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Write report" || got.Quadrant != model.Q1 || got.Notes != "quarterly" {
		t.Fatalf("Get returned %+v", got)
	}
	list, err := s.List(model.Q1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("List(Q1) = %d tasks, want 1", len(list))
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	s := openMem(t)
	if err := s.Create(&model.Task{Title: "", Quadrant: model.Q1}); err == nil {
		t.Fatal("empty title should be rejected")
	}
	if err := s.Create(&model.Task{Title: "x", Quadrant: model.QNone}); err == nil {
		t.Fatal("invalid quadrant should be rejected")
	}
}

func TestGetNotFound(t *testing.T) {
	s := openMem(t)
	if _, err := s.Get(999); err == nil {
		t.Fatal("Get on a missing id should error")
	}
}

func TestUpdateAndSetDone(t *testing.T) {
	s := openMem(t)
	task := model.Task{Title: "Task", Quadrant: model.Q2}
	_ = s.Create(&task)

	task.Title = "Task renamed"
	task.Quadrant = model.Q3
	if err := s.Update(&task); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(task.ID)
	if got.Title != "Task renamed" || got.Quadrant != model.Q3 {
		t.Fatalf("Update did not persist: %+v", got)
	}

	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if err := s.SetDone(task.ID, true, now); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(task.ID)
	if !got.Done {
		t.Fatal("SetDone did not mark done")
	}
	if got.CompletedAt == nil {
		t.Fatal("SetDone should record completion time")
	}
}

func TestMove(t *testing.T) {
	s := openMem(t)
	task := model.Task{Title: "Move me", Quadrant: model.Q1}
	_ = s.Create(&task)
	if err := s.Move(task.ID, model.Q4, 2.5); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(task.ID)
	if got.Quadrant != model.Q4 {
		t.Fatalf("Move did not change quadrant: %+v", got)
	}
	if got.Position != 2.5 {
		t.Fatalf("Move did not set position: %v", got.Position)
	}
}

func TestDelete(t *testing.T) {
	s := openMem(t)
	task := model.Task{Title: "Delete me", Quadrant: model.Q1}
	_ = s.Create(&task)
	if err := s.Delete(task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(task.ID); err == nil {
		t.Fatal("task still present after Delete")
	}
}

func TestTrashLifecycle(t *testing.T) {
	s := openMem(t)
	a := model.Task{Title: "Keep me", Quadrant: model.Q1}
	b := model.Task{Title: "Delete me", Quadrant: model.Q2}
	if err := s.Create(&a); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(&b); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"work", "urgent"} {
		if err := s.AttachTag(b.ID, name); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.Delete(b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(b.ID); err == nil {
		t.Fatal("trashed task should not be visible through Get")
	}
	if all, _ := s.All(); len(all) != 1 || all[0].ID != a.ID {
		t.Fatalf("All after Delete = %+v, want only the active task", all)
	}
	if counts, _ := s.TagCounts(); len(counts) != 2 || counts[0].Count != 0 || counts[1].Count != 0 {
		t.Fatalf("TagCounts should ignore trashed tasks: %+v", counts)
	}

	trash, err := s.Trash()
	if err != nil {
		t.Fatal(err)
	}
	if len(trash) != 1 || trash[0].ID != b.ID || trash[0].DeletedAt == nil {
		t.Fatalf("Trash = %+v, want the deleted task with DeletedAt", trash)
	}
	if len(trash[0].Tags) != 2 {
		t.Fatalf("trashed task lost its tags: %+v", trash[0].Tags)
	}

	if err := s.RestoreTask(b.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(b.ID)
	if err != nil || got.DeletedAt != nil || len(got.Tags) != 2 {
		t.Fatalf("RestoreTask = %+v, %v; want active task with tags", got, err)
	}
	if counts, _ := s.TagCounts(); len(counts) != 2 || counts[0].Count != 1 || counts[1].Count != 1 {
		t.Fatalf("TagCounts after restore = %+v", counts)
	}
	if trash, _ := s.Trash(); len(trash) != 0 {
		t.Fatalf("Trash after restore = %+v, want empty", trash)
	}

	if err := s.Delete(b.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.PurgeTask(b.ID); err != nil {
		t.Fatal(err)
	}
	if trash, _ := s.Trash(); len(trash) != 0 {
		t.Fatalf("Trash after purge = %+v, want empty", trash)
	}

	if err := s.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.EmptyTrash(); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.All(); len(all) != 0 {
		t.Fatalf("All after EmptyTrash = %+v, want empty", all)
	}

	// Only tasks deleted before the cutoff are purged; active tasks stay.
	old := model.Task{Title: "Old delete", Quadrant: model.Q1}
	fresh := model.Task{Title: "Fresh delete", Quadrant: model.Q1}
	active := model.Task{Title: "Active", Quadrant: model.Q1}
	for _, task := range []*model.Task{&old, &fresh, &active} {
		if err := s.Create(task); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Delete(old.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(fresh.ID); err != nil {
		t.Fatal(err)
	}
	cutoff := time.Now().Add(-TrashRetention)
	// Make the old deletion precede the cutoff by rewriting its timestamp.
	older := cutoff.Add(-time.Hour)
	if _, err := s.db.Exec(`UPDATE tasks SET deleted_at = ? WHERE id = ?`, formatTime(&older), old.ID); err != nil {
		t.Fatal(err)
	}
	n, err := s.PurgeTrashBefore(cutoff)
	if err != nil || n != 1 {
		t.Fatalf("PurgeTrashBefore = %d, %v; want 1", n, err)
	}
	if got, err := s.Get(active.ID); err != nil || got.Title != "Active" {
		t.Fatalf("active task was affected: %+v, %v", got, err)
	}
	if trash, _ := s.Trash(); len(trash) != 1 || trash[0].ID != fresh.ID {
		t.Fatalf("Trash after purge = %+v, want only the fresh deletion", trash)
	}
}

func TestOpenMigratesDeletedAt(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	// Create a database with the pre-trash schema, then open it with Open.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE tasks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		notes TEXT NOT NULL DEFAULT '',
		quadrant INTEGER NOT NULL,
		done INTEGER NOT NULL DEFAULT 0,
		due TEXT,
		remind_at TEXT,
		reminded INTEGER NOT NULL DEFAULT 0,
		position REAL NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		completed_at TEXT
	);`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO tasks (title, quadrant, created_at, updated_at) VALUES ('Old task', 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	all, err := s.All()
	if err != nil || len(all) != 1 || all[0].Title != "Old task" {
		t.Fatalf("migrated All = %+v, %v", all, err)
	}
	if err := s.Delete(all[0].ID); err != nil {
		t.Fatal(err)
	}
	if trash, err := s.Trash(); err != nil || len(trash) != 1 {
		t.Fatalf("migrated Trash = %+v, %v", trash, err)
	}
}

func TestSearch(t *testing.T) {
	s := openMem(t)
	_ = s.Create(&model.Task{Title: "Buy milk", Quadrant: model.Q4})
	_ = s.Create(&model.Task{Title: "Finish proposal", Quadrant: model.Q1, Notes: "urgent"})
	_ = s.Create(&model.Task{Title: "Read book", Quadrant: model.Q2})

	got, err := s.Search("proposal", model.QNone, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Finish proposal" {
		t.Fatalf("Search by title = %+v", got)
	}

	got, err = s.Search("urgent", model.QNone, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Finish proposal" {
		t.Fatalf("Search by notes = %+v", got)
	}

	got, err = s.Search("", model.Q2, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Read book" {
		t.Fatalf("Search by quadrant = %+v", got)
	}
}

func TestTags(t *testing.T) {
	s := openMem(t)
	task := model.Task{Title: "Tagged", Quadrant: model.Q1}
	_ = s.Create(&task)
	if err := s.AttachTag(task.ID, "work"); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachTag(task.ID, "urgent"); err != nil {
		t.Fatal(err)
	}

	tags, err := s.Tags()
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 {
		t.Fatalf("Tags = %+v, want 2", tags)
	}

	got, err := s.Search("", model.QNone, "work")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Tagged" {
		t.Fatalf("Search by tag = %+v", got)
	}

	withTags, err := s.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(withTags.Tags) != 2 {
		t.Fatalf("task tags = %+v, want 2", withTags.Tags)
	}

	if err := s.DetachTag(task.ID, "work"); err != nil {
		t.Fatal(err)
	}
	after, _ := s.Get(task.ID)
	if len(after.Tags) != 1 || after.Tags[0].Name != "urgent" {
		t.Fatalf("after DetachTag = %+v", after.Tags)
	}
}

func TestTagMaintenance(t *testing.T) {
	s := openMem(t)
	var a, b, c model.Task
	for i, task := range []*model.Task{&a, &b, &c} {
		task.Title = "Task " + string(rune('a'+i))
		task.Quadrant = model.Q1
		if err := s.Create(task); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"work", "work", "typo"} {
		if err := s.AttachTag(a.ID, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AttachTag(b.ID, "work"); err != nil {
		t.Fatal(err)
	}
	if err := s.AttachTag(c.ID, "typo"); err != nil {
		t.Fatal(err)
	}

	counts, err := s.TagCounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 2 || counts[0].Name != "typo" || counts[0].Count != 2 ||
		counts[1].Name != "work" || counts[1].Count != 2 {
		t.Fatalf("TagCounts = %+v", counts)
	}

	// Rename to a new name: links follow.
	if err := s.RenameTag("typo", "fixed"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(a.ID)
	if len(got.Tags) != 2 || got.Tags[0].Name != "fixed" || got.Tags[1].Name != "work" {
		t.Fatalf("after rename = %+v", got.Tags)
	}

	// Rename onto an existing tag: links merge and the old definition disappears.
	if err := s.RenameTag("fixed", "work"); err != nil {
		t.Fatal(err)
	}
	tags, _ := s.Tags()
	if len(tags) != 1 || tags[0].Name != "work" {
		t.Fatalf("after merge Tags = %+v", tags)
	}
	counts, _ = s.TagCounts()
	if len(counts) != 1 || counts[0].Count != 3 {
		t.Fatalf("after merge TagCounts = %+v", counts)
	}
	got, _ = s.Get(a.ID)
	if len(got.Tags) != 1 || got.Tags[0].Name != "work" {
		t.Fatalf("after merge task tags = %+v", got.Tags)
	}

	if err := s.RenameTag("work", "  "); err != ErrEmptyTagName {
		t.Fatalf("blank rename error = %v, want ErrEmptyTagName", err)
	}
	if err := s.RenameTag("missing", "x"); err == nil {
		t.Fatal("renaming a missing tag should error")
	}

	// Delete returns the task IDs so the UI can offer Undo, and clears links.
	ids, err := s.DeleteTag("work")
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 3 {
		t.Fatalf("DeleteTag affected %d tasks, want 3", len(ids))
	}
	tags, _ = s.Tags()
	if len(tags) != 0 {
		t.Fatalf("tags after delete = %+v, want none", tags)
	}
	got, _ = s.Get(a.ID)
	if len(got.Tags) != 0 {
		t.Fatalf("task tags after delete = %+v, want none", got.Tags)
	}
	for _, id := range ids {
		if err := s.AttachTag(id, "work"); err != nil {
			t.Fatal(err)
		}
	}
	counts, _ = s.TagCounts()
	if len(counts) != 1 || counts[0].Count != 3 {
		t.Fatalf("after undo TagCounts = %+v", counts)
	}
	if _, err := s.DeleteTag("work"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteTag("work"); err == nil {
		t.Fatal("deleting a missing tag should error")
	}
}

func TestDueAndMarkReminded(t *testing.T) {
	s := openMem(t)
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)

	a := model.Task{Title: "Overdue reminder", Quadrant: model.Q1, RemindAt: &past}
	_ = s.Create(&a)
	b := model.Task{Title: "Future reminder", Quadrant: model.Q1, RemindAt: &future}
	_ = s.Create(&b)
	c := model.Task{Title: "No reminder", Quadrant: model.Q1}
	_ = s.Create(&c)

	due, err := s.Due(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 || due[0].Title != "Overdue reminder" {
		t.Fatalf("Due = %+v, want only the overdue task", due)
	}

	if err := s.MarkReminded(a.ID); err != nil {
		t.Fatal(err)
	}
	due, err = s.Due(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 0 {
		t.Fatalf("Due after MarkReminded = %+v, want none", due)
	}
}

func TestAllOrdering(t *testing.T) {
	s := openMem(t)
	_ = s.Create(&model.Task{Title: "q2", Quadrant: model.Q2, Position: 1})
	_ = s.Create(&model.Task{Title: "q1a", Quadrant: model.Q1, Position: 2})
	_ = s.Create(&model.Task{Title: "q1b", Quadrant: model.Q1, Position: 1})

	all, err := s.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("All = %d, want 3", len(all))
	}
	if all[0].Quadrant != model.Q1 || all[0].Title != "q1b" {
		t.Fatalf("first task = %+v, want q1b (quadrant 1, position 1)", all[0])
	}
}

func TestSettings(t *testing.T) {
	s := openMem(t)
	if v, err := s.Setting("theme"); err != nil || v != "" {
		t.Fatalf("unset Setting = %q, %v; want empty", v, err)
	}
	if err := s.SetSetting("theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Setting("theme"); err != nil || v != "dark" {
		t.Fatalf("Setting = %q, %v; want dark", v, err)
	}
	if err := s.SetSetting("theme", "light"); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Setting("theme"); err != nil || v != "light" {
		t.Fatalf("overwritten Setting = %q, %v; want light", v, err)
	}
}

func TestDatabaseFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes do not apply to Windows")
	}
	path := filepath.Join(t.TempDir(), "matrix.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("database mode = %04o, want 0600", got)
	}
}

func TestClaimDueAtomicAndTimezones(t *testing.T) {
	s := openMem(t)
	zone := time.FixedZone("UTC+8", 8*3600)
	remind := time.Date(2026, 12, 27, 10, 0, 0, 0, zone) // 02:00 UTC
	due := remind.Add(-time.Minute)
	task := model.Task{Title: "提醒", Quadrant: model.Q1, RemindAt: &due}
	if err := s.Create(&task); err != nil {
		t.Fatal(err)
	}
	// One nanosecond early: no claim.
	early, err := s.ClaimDue(due.Add(-time.Nanosecond))
	if err != nil || len(early) != 0 {
		t.Fatalf("early ClaimDue = %d, %v; want 0", len(early), err)
	}
	// A different local zone representing the same instant must still match.
	otherZone := time.FixedZone("UTC-5", -5*3600)
	claimed, err := s.ClaimDue(remind.In(otherZone))
	if err != nil || len(claimed) != 1 || claimed[0].ID != task.ID {
		t.Fatalf("ClaimDue = %+v, %v; want task %d", claimed, err, task.ID)
	}
	again, err := s.ClaimDue(remind.Add(time.Hour))
	if err != nil || len(again) != 0 {
		t.Fatalf("second ClaimDue = %d, %v; want 0 (duplicate notification)", len(again), err)
	}
}

func TestLegacyTimestampMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "matrix.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec(`INSERT INTO tasks (title, notes, quadrant, due, remind_at, created_at, updated_at, position)
		VALUES (?,?,?,?,?,?,?,?)`, "旧数据", "", 1,
		"2026-12-30T00:00:00+08:00", "2026-12-27T10:00:00+08:00",
		"2026-12-27T01:00:00+08:00", "2026-12-27T01:00:00+08:00", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	got, err := s.Get(1)
	if err != nil {
		t.Fatal(err)
	}
	// Legacy "2026-12-30T00:00:00+08:00" is the same instant as
	// 2026-12-29T16:00:00Z; migration normalizes to UTC, so compare instants
	// rather than a local calendar day that depends on the runner's TZ.
	wantDue := time.Date(2026, 12, 29, 16, 0, 0, 0, time.UTC)
	if got.Due == nil || !got.Due.Equal(wantDue) {
		t.Fatalf("migrated due date = %v, want %v", got.Due, wantDue)
	}
	claimed, err := s.ClaimDue(time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC))
	if err != nil || len(claimed) != 1 {
		t.Fatalf("ClaimDue on migrated row = %d, %v; want 1", len(claimed), err)
	}
}

func TestAtomicCreateAndBatch(t *testing.T) {
	s := openMem(t)
	first := model.Task{Title: "第一个", Quadrant: model.Q2}
	second := model.Task{Title: "", Quadrant: model.Q2} // invalid
	if err := s.BatchCreate([]*model.Task{&first, &second}); err == nil {
		t.Fatal("BatchCreate accepted an invalid task")
	}
	if all, err := s.All(); err != nil || len(all) != 0 {
		t.Fatalf("All after failed batch = %d, %v; want 0", len(all), err)
	}
	a := model.Task{Title: "A", Quadrant: model.Q1}
	b := model.Task{Title: "B", Quadrant: model.Q1}
	if err := s.CreateAtEnd(&a, []string{"工作"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateAtEnd(&b, nil); err != nil {
		t.Fatal(err)
	}
	if a.Position >= b.Position {
		t.Fatalf("positions did not increase: %g, %g", a.Position, b.Position)
	}
	if err := s.MoveAtEnd(a.ID, model.Q3); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(a.ID)
	if err != nil || got.Quadrant != model.Q3 {
		t.Fatalf("moved task = %+v, %v; want Q3", got, err)
	}
	if err := s.MoveAtEnd(9999, model.Q1); err == nil {
		t.Fatal("MoveAtEnd on a missing task should fail")
	}
}

func TestWriteMissingTaskReturnsNotFound(t *testing.T) {
	s := openMem(t)
	missing := model.Task{ID: 9999, Title: "不存在", Quadrant: model.Q1}
	now := time.Now()
	checks := map[string]error{
		"Update":       s.Update(&missing),
		"Delete":       s.Delete(missing.ID),
		"PurgeTask":    s.PurgeTask(missing.ID),
		"SetDone":      s.SetDone(missing.ID, true, now),
		"Move":         s.Move(missing.ID, model.Q2, 1),
		"MarkReminded": s.MarkReminded(missing.ID),
	}
	for name, err := range checks {
		var nf *ErrNotFound
		if !errors.As(err, &nf) || nf.ID != missing.ID {
			t.Fatalf("%s on missing task = %v, want ErrNotFound{ID:%d}", name, err, missing.ID)
		}
	}
}

func TestSearchEscapesLikeWildcards(t *testing.T) {
	s := openMem(t)
	plain := model.Task{Title: "写周报", Quadrant: model.Q1}
	percent := model.Task{Title: "完成 50% 报告", Quadrant: model.Q1}
	for _, task := range []*model.Task{&plain, &percent} {
		if err := s.Create(task); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Search("%", model.QNone, "")
	if err != nil || len(got) != 1 || got[0].ID != percent.ID {
		t.Fatalf("Search(\"%%\") = %+v, %v; want only the literal percent task", got, err)
	}
	got, err = s.Search("_", model.QNone, "")
	if err != nil || len(got) != 0 {
		t.Fatalf("Search(\"_\") = %+v, %v; want no matches", got, err)
	}
	got, err = s.Search("周报", model.QNone, "")
	if err != nil || len(got) != 1 || got[0].ID != plain.ID {
		t.Fatalf("Search(\"周报\") = %+v, %v; want plain task", got, err)
	}
}
