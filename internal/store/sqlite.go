// SQLite connection setup, schema, migrations and shared SQL helpers.
package store

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/riversoong/matrix/internal/model"
	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS tasks (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	title       TEXT NOT NULL,
	notes       TEXT NOT NULL DEFAULT '',
	quadrant    INTEGER NOT NULL,
	done        INTEGER NOT NULL DEFAULT 0,
	due         TEXT,
	remind_at   TEXT,
	reminded    INTEGER NOT NULL DEFAULT 0,
	position    REAL NOT NULL DEFAULT 0,
	created_at   TEXT NOT NULL,
	updated_at   TEXT NOT NULL,
	completed_at TEXT,
	deleted_at   TEXT
);
CREATE TABLE IF NOT EXISTS tags (
	id   INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS task_tags (
	task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	tag_id  INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
	PRIMARY KEY (task_id, tag_id)
);
CREATE INDEX IF NOT EXISTS idx_tasks_quadrant ON tasks(quadrant, position);
CREATE INDEX IF NOT EXISTS idx_tasks_due ON tasks(remind_at);
CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`

// SQLite is a Repository backed by a modernc.org/sqlite database.
type SQLite struct{ db *sql.DB }

// Open opens (or creates) the database at path, applying the schema. A path of
// ":memory:" gives a private in-memory database, which tests use.
func Open(path string) (*SQLite, error) {
	dsn := path
	if path != ":memory:" && !strings.Contains(path, "?") {
		// BEGIN IMMEDIATE makes read-modify-write transactions atomic across
		// the GUI and MCP subcommands sharing the same database file.
		dsn += "?_txlock=immediate"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite writes serialize anyway; keep it simple.
	// GUI and MCP subcommands may run as separate processes against the same file.
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		return openFail(db, err)
	}
	if _, err := db.Exec(`PRAGMA journal_mode = WAL`); err != nil {
		return openFail(db, err)
	}
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		return openFail(db, err)
	}
	if _, err := db.Exec(schema); err != nil {
		return openFail(db, err)
	}
	// Databases created before the trash existed have no deleted_at column.
	rows, err := db.Query(`PRAGMA table_info(tasks)`)
	if err != nil {
		return openFail(db, err)
	}
	hasDeletedAt := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
			return openRowsFail(db, rows, err)
		}
		if name == "deleted_at" {
			hasDeletedAt = true
		}
	}
	if err := rows.Err(); err != nil {
		return openRowsFail(db, rows, err)
	}
	_ = rows.Close()
	if !hasDeletedAt {
		if _, err := db.Exec(`ALTER TABLE tasks ADD COLUMN deleted_at TEXT`); err != nil {
			return openFail(db, err)
		}
	}
	// Earlier versions stored RFC3339 with local UTC offsets and no sub-second
	// precision. String comparisons across offsets are not chronological, so
	// normalize every legacy timestamp to UTC with fixed nanosecond digits.
	// strftime parses RFC3339 offsets and normalizes them to UTC.
	for _, col := range []string{"due", "remind_at", "created_at", "updated_at", "completed_at", "deleted_at"} {
		stmt := `UPDATE tasks SET ` + col + ` = strftime('%Y-%m-%dT%H:%M:%S.000000000Z', ` + col + `)
			WHERE ` + col + ` IS NOT NULL AND ` + col + ` NOT LIKE '%Z'`
		if _, err := db.Exec(stmt); err != nil {
			return openFail(db, err)
		}
	}
	// Tasks and user-configured AI API keys live here in plaintext. The parent
	// directory is 0700, but pin the file mode too so a relaxed umask or a copy
	// of the database does not make it readable by other local users.
	if path != ":memory:" {
		for _, p := range []string{path, path + "-wal", path + "-shm"} {
			if err := os.Chmod(p, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
				return openFail(db, err)
			}
		}
	}
	return &SQLite{db: db}, nil
}

// Close releases the database handle.
func (s *SQLite) Close() error { return s.db.Close() }

// openFail and openRowsFail release resources on an Open error path while
// preserving the original failure as the returned error.
func openFail(db *sql.DB, err error) (*SQLite, error) {
	_ = db.Close()
	return nil, err
}

func openRowsFail(db *sql.DB, rows *sql.Rows, err error) (*SQLite, error) {
	_ = rows.Close()
	return openFail(db, err)
}

func scanTask(rows interface{ Scan(...any) error }) (model.Task, error) {
	var (
		t                                                   model.Task
		quadrant                                            int
		done, reminded                                      int
		due, remindAt, completedAt, created, upd, deletedAt sql.NullString
	)
	if err := rows.Scan(&t.ID, &t.Title, &t.Notes, &quadrant, &done, &due, &remindAt, &reminded,
		&t.Position, &created, &upd, &completedAt, &deletedAt); err != nil {
		return model.Task{}, err
	}
	t.Quadrant = model.Quadrant(quadrant)
	t.Done = done != 0
	t.Reminded = reminded != 0
	t.Due = parseTime(due)
	t.RemindAt = parseTime(remindAt)
	t.CompletedAt = parseTime(completedAt)
	t.DeletedAt = parseTime(deletedAt)
	t.CreatedAt = orTime(parseTime(created))
	t.UpdatedAt = orTime(parseTime(upd))
	return t, nil
}

func parseTime(s sql.NullString) *time.Time {
	if !s.Valid || s.String == "" {
		return nil
	}
	// Format timeLayout is a superset of RFC3339; convert to the local zone so
	// calendar dates (due dates are local midnights) keep their day when shown.
	if ts, err := time.Parse(time.RFC3339, s.String); err == nil {
		local := ts.Local()
		return &local
	}
	return nil
}

// orTime dereferences p, returning fallback when p is nil.
func orTime(p *time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return *p
}

// timeLayout is UTC with fixed-width nanoseconds so lexicographic SQLite string
// comparison matches chronological order across time zones and sub-second values.
const timeLayout = "2006-01-02T15:04:05.000000000Z"

func formatTime(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return t.UTC().Format(timeLayout)
}
func b(v bool) int {
	if v {
		return 1
	}
	return 0
}

// affected returns ErrNotFound when an UPDATE/DELETE matched no live row.
func affected(res sql.Result, id int64) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return &ErrNotFound{ID: id}
	}
	return nil
}

// Update overwrites a task's editable fields.
