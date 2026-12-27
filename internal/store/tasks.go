// Task queries, writes, search, reminders and tag attachment helpers.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/riversoong/matrix/internal/model"
	"strings"
	"time"
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// All SQL statements are fixed strings with bound parameters. No user input is
// ever concatenated into a query, including optional search filters and IN
// lists (which use json_each with a JSON array parameter). The only dynamic
// identifiers are compile-time column names in the legacy time-format migration.
const (
	listTasksSQL = `SELECT id, title, notes, quadrant, done, due, remind_at, reminded,
		position, created_at, updated_at, completed_at, deleted_at
		FROM tasks WHERE deleted_at IS NULL AND quadrant = ? ORDER BY position, id`
	allTasksSQL = `SELECT id, title, notes, quadrant, done, due, remind_at, reminded,
		position, created_at, updated_at, completed_at, deleted_at
		FROM tasks WHERE deleted_at IS NULL ORDER BY quadrant, position, id`
	getTaskSQL = `SELECT id, title, notes, quadrant, done, due, remind_at, reminded,
		position, created_at, updated_at, completed_at, deleted_at
		FROM tasks WHERE id = ? AND deleted_at IS NULL`
	trashSQL = `SELECT id, title, notes, quadrant, done, due, remind_at, reminded,
		position, created_at, updated_at, completed_at, deleted_at
		FROM tasks WHERE deleted_at IS NOT NULL ORDER BY deleted_at DESC, id DESC`
	dueTasksSQL = `SELECT id, title, notes, quadrant, done, due, remind_at, reminded,
		position, created_at, updated_at, completed_at, deleted_at
		FROM tasks WHERE deleted_at IS NULL AND reminded = 0 AND remind_at IS NOT NULL
		AND remind_at <= ? ORDER BY remind_at`
	searchTasksSQL = `SELECT id, title, notes, quadrant, done, due, remind_at, reminded,
		position, created_at, updated_at, completed_at, deleted_at
		FROM tasks WHERE deleted_at IS NULL
		AND (? = 0 OR quadrant = ?)
		AND (? = '' OR title LIKE ? ESCAPE '\' OR notes LIKE ? ESCAPE '\')
		ORDER BY quadrant, position, id`
	searchTaggedSQL = `SELECT tasks.id, tasks.title, tasks.notes, tasks.quadrant, tasks.done, tasks.due,
		tasks.remind_at, tasks.reminded, tasks.position, tasks.created_at, tasks.updated_at,
		tasks.completed_at, tasks.deleted_at
		FROM tasks
		JOIN task_tags tt ON tt.task_id = tasks.id
		JOIN tags tg ON tg.id = tt.tag_id
		WHERE tg.name = ? AND tasks.deleted_at IS NULL
		AND (? = 0 OR tasks.quadrant = ?)
		AND (? = '' OR tasks.title LIKE ? ESCAPE '\' OR tasks.notes LIKE ? ESCAPE '\')
		ORDER BY tasks.quadrant, tasks.position, tasks.id`
	attachTagsSQL = `SELECT tt.task_id, tg.id, tg.name FROM task_tags tt
		JOIN tags tg ON tg.id = tt.tag_id
		WHERE tt.task_id IN (SELECT value FROM json_each(?))
		ORDER BY tg.name`
)

// List returns the active tasks of one quadrant ordered by position.
func (s *SQLite) List(q model.Quadrant) ([]model.Task, error) {
	rows, err := s.db.Query(listTasksSQL, int(q))
	if err != nil {
		return nil, err
	}
	return s.collect(rows)
}

// All returns every active task ordered by quadrant then position.
func (s *SQLite) All() ([]model.Task, error) {
	rows, err := s.db.Query(allTasksSQL)
	if err != nil {
		return nil, err
	}
	return s.collect(rows)
}

func (s *SQLite) collect(rows *sql.Rows) ([]model.Task, error) {
	return collectFrom(rows, s.db.Query)
}

// collectFrom reads rows and attaches tags using the same query runner, so a
// caller holding a transaction can read tasks without deadlocking on a single
// pooled connection.
func collectFrom(rows *sql.Rows, query func(string, ...any) (*sql.Rows, error)) ([]model.Task, error) {
	var out []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	// Release the cursor before the tag query on the same connection.
	_ = rows.Close()
	if len(out) == 0 {
		return nil, nil
	}
	return attachTagsWith(out, query)
}

// Get returns one task by id.
func (s *SQLite) Get(id int64) (model.Task, error) {
	rows, err := s.db.Query(getTaskSQL, id)
	if err != nil {
		return model.Task{}, err
	}
	var (
		t     model.Task
		found bool
	)
	if rows.Next() {
		t, err = scanTask(rows)
		if err != nil {
			_ = rows.Close()
			return model.Task{}, err
		}
		found = true
	}
	// The connection must be released before attachTags runs its query: with
	// one connection the second query would otherwise wait on the first.
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return model.Task{}, err
	}
	_ = rows.Close()
	if !found {
		return model.Task{}, &ErrNotFound{ID: id}
	}
	withTags, err := s.attachTags([]model.Task{t})
	if err != nil {
		return model.Task{}, err
	}
	return withTags[0], nil
}

// Create stores a new task.
func (s *SQLite) Create(t *model.Task) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := createInTx(tx, t); err != nil {
		return err
	}
	return tx.Commit()
}

// CreateAtEnd stores a new task with its tags, appending it after the last task
// in its quadrant. Position calculation, insert and tag links share one
// transaction so concurrent GUI/MCP writers cannot collide on position.
func (s *SQLite) CreateAtEnd(t *model.Task, tags []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	t.Position = 0
	if err := createInTx(tx, t); err != nil {
		return err
	}
	if err := attachTagsTx(tx, t.ID, tags); err != nil {
		return err
	}
	return tx.Commit()
}

// BatchCreate stores all tasks atomically, each appended to its quadrant and
// linked to the tags named in its Tags field.
func (s *SQLite) BatchCreate(tasks []*model.Task) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, t := range tasks {
		t.Position = 0
		if err := createInTx(tx, t); err != nil {
			return err
		}
		names := make([]string, 0, len(t.Tags))
		for _, tag := range t.Tags {
			names = append(names, tag.Name)
		}
		if err := attachTagsTx(tx, t.ID, names); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func createInTx(tx *sql.Tx, t *model.Task) error {
	if err := t.Validate(); err != nil {
		return err
	}
	now := time.Now()
	t.CreatedAt, t.UpdatedAt = now, now
	if t.Position == 0 {
		var last float64
		if err := tx.QueryRow(
			`SELECT COALESCE(MAX(position), 0) FROM tasks WHERE deleted_at IS NULL AND quadrant = ?`,
			int(t.Quadrant)).Scan(&last); err != nil {
			return err
		}
		t.Position = last + 1
	}
	res, err := tx.Exec(
		`INSERT INTO tasks (title, notes, quadrant, done, due, remind_at, reminded, position, created_at, updated_at, completed_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		t.Title, t.Notes, int(t.Quadrant), b(t.Done), formatTime(t.Due), formatTime(t.RemindAt),
		b(t.Reminded), t.Position, formatTime(&t.CreatedAt), formatTime(&t.UpdatedAt), formatTime(t.CompletedAt))
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	t.ID = id
	return nil
}
func (s *SQLite) Update(t *model.Task) error {
	if err := t.Validate(); err != nil {
		return err
	}
	t.UpdatedAt = time.Now()
	res, err := s.db.Exec(
		`UPDATE tasks SET title=?, notes=?, quadrant=?, done=?, due=?, remind_at=?, reminded=?, position=?, updated_at=?, completed_at=?
		 WHERE id=? AND deleted_at IS NULL`,
		t.Title, t.Notes, int(t.Quadrant), b(t.Done), formatTime(t.Due), formatTime(t.RemindAt),
		b(t.Reminded), t.Position, formatTime(&t.UpdatedAt), formatTime(t.CompletedAt), t.ID)
	if err != nil {
		return err
	}
	return affected(res, t.ID)
}

// Delete moves a task to the trash, keeping its tags for a possible restore.
func (s *SQLite) Delete(id int64) error {
	now := time.Now()
	res, err := s.db.Exec(`UPDATE tasks SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`,
		formatTime(&now), id)
	if err != nil {
		return err
	}
	return affected(res, id)
}

// Trash returns the deleted tasks ordered by deletion time, newest first.
func (s *SQLite) Trash() ([]model.Task, error) {
	rows, err := s.db.Query(trashSQL)
	if err != nil {
		return nil, err
	}
	return s.collect(rows)
}

// RestoreTask takes a task out of the trash with its original ID and tag links.
func (s *SQLite) RestoreTask(id int64) error {
	res, err := s.db.Exec(`UPDATE tasks SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return &ErrNotFound{ID: id}
	}
	return err
}

// PurgeTask permanently removes one task from the trash; its tag links cascade.
func (s *SQLite) PurgeTask(id int64) error {
	res, err := s.db.Exec(`DELETE FROM tasks WHERE id = ? AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return err
	}
	return affected(res, id)
}

// EmptyTrash permanently removes every trashed task.
func (s *SQLite) EmptyTrash() error {
	_, err := s.db.Exec(`DELETE FROM tasks WHERE deleted_at IS NOT NULL`)
	return err
}

// PurgeTrashBefore permanently removes tasks whose deletion time precedes cutoff.
func (s *SQLite) PurgeTrashBefore(cutoff time.Time) (int, error) {
	res, err := s.db.Exec(`DELETE FROM tasks WHERE deleted_at IS NOT NULL AND deleted_at < ?`,
		formatTime(&cutoff))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// SetDone flips the done flag.
func (s *SQLite) SetDone(id int64, done bool, now time.Time) error {
	var completed any
	if done {
		completed = formatTime(&now)
	}
	res, err := s.db.Exec(`UPDATE tasks SET done=?, completed_at=?, updated_at=? WHERE id=? AND deleted_at IS NULL`,
		b(done), completed, formatTime(&now), id)
	if err != nil {
		return err
	}
	return affected(res, id)
}

// Move relocates a task to another quadrant at a position.
func (s *SQLite) Move(id int64, q model.Quadrant, position float64) error {
	now := time.Now()
	res, err := s.db.Exec(`UPDATE tasks SET quadrant=?, position=?, updated_at=? WHERE id=? AND deleted_at IS NULL`,
		int(q), position, formatTime(&now), id)
	if err != nil {
		return err
	}
	return affected(res, id)
}

// MoveAtEnd relocates a task to the end of q in one transaction, so concurrent
// moves into the same quadrant cannot calculate the same position.
func (s *SQLite) MoveAtEnd(id int64, q model.Quadrant) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRow(`SELECT 1 FROM tasks WHERE id = ? AND deleted_at IS NULL`, id).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &ErrNotFound{ID: id}
		}
		return err
	}
	var last float64
	if err := tx.QueryRow(
		`SELECT COALESCE(MAX(position), 0) FROM tasks WHERE deleted_at IS NULL AND quadrant = ?`,
		int(q)).Scan(&last); err != nil {
		return err
	}
	now := time.Now()
	_, err = tx.Exec(`UPDATE tasks SET quadrant=?, position=?, updated_at=? WHERE id=?`,
		int(q), last+1, formatTime(&now), id)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Search filters by title/notes substring, optionally by quadrant and tag.
func (s *SQLite) Search(query string, q model.Quadrant, tag string) ([]model.Task, error) {
	query = strings.TrimSpace(query)
	tag = strings.TrimSpace(tag)
	quadrant := 0
	if q.Valid() {
		quadrant = int(q)
	}
	like := ""
	if query != "" {
		like = "%" + likeEscaper.Replace(query) + "%"
	}
	args := []any{quadrant, quadrant, query, like, like}
	var (
		rows *sql.Rows
		err  error
	)
	if tag != "" {
		rows, err = s.db.Query(searchTaggedSQL, append([]any{tag}, args...)...)
	} else {
		rows, err = s.db.Query(searchTasksSQL, args...)
	}
	if err != nil {
		return nil, err
	}
	return s.collect(rows)
}

// Tags returns every tag ordered by name.
func (s *SQLite) Due(now time.Time) ([]model.Task, error) {
	rows, err := s.db.Query(dueTasksSQL, formatTime(&now))
	if err != nil {
		return nil, err
	}
	return s.collect(rows)
}

// ClaimDue atomically selects due tasks and marks them reminded in one
// transaction. Two processes polling the same database cannot deliver the
// same notification twice.
func (s *SQLite) ClaimDue(now time.Time) ([]model.Task, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit
	rows, err := tx.Query(dueTasksSQL, formatTime(&now))
	if err != nil {
		return nil, err
	}
	tasks, err := collectFrom(rows, tx.Query)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, tx.Commit()
	}
	ids := make([]int64, len(tasks))
	for i, t := range tasks {
		ids[i] = t.ID
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE tasks SET reminded = 1 WHERE id IN (SELECT value FROM json_each(?))`, string(encoded)); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return tasks, nil
}

// MarkReminded flags a task's reminder as delivered.
func (s *SQLite) MarkReminded(id int64) error {
	res, err := s.db.Exec(`UPDATE tasks SET reminded = 1 WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return affected(res, id)
}

// attachTags loads tags for the given tasks in one query and sets t.Tags.
func (s *SQLite) attachTags(tasks []model.Task) ([]model.Task, error) {
	return attachTagsWith(tasks, s.db.Query)
}

func attachTagsWith(tasks []model.Task, query func(string, ...any) (*sql.Rows, error)) ([]model.Task, error) {
	if len(tasks) == 0 {
		return tasks, nil
	}
	byID := make(map[int64][]model.Tag, len(tasks))
	ids := make([]int64, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := query(attachTagsSQL, string(encoded))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var taskID, tagID int64
		var name string
		if err := rows.Scan(&taskID, &tagID, &name); err != nil {
			return nil, err
		}
		byID[taskID] = append(byID[taskID], model.Tag{ID: tagID, Name: name})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range tasks {
		if tags := byID[tasks[i].ID]; len(tags) > 0 {
			tasks[i].Tags = tags
		}
	}
	return tasks, nil
}
