// Tag listing, renaming, deletion and task-tag link maintenance.
package store

import (
	"database/sql"
	"errors"
	"github.com/riversoong/matrix/internal/model"
	"strings"
)

func (s *SQLite) Tags() ([]model.Tag, error) {
	rows, err := s.db.Query(`SELECT id, name FROM tags ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.Tag
	for rows.Next() {
		var t model.Tag
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TagCounts returns every tag with the number of tasks carrying it, ordered by
// name. Tags with no tasks are included with Count 0.
func (s *SQLite) TagCounts() ([]model.TagCount, error) {
	rows, err := s.db.Query(`SELECT tg.id, tg.name, COUNT(t.id)
		FROM tags tg
		LEFT JOIN task_tags tt ON tt.tag_id = tg.id
		LEFT JOIN tasks t ON t.id = tt.task_id AND t.deleted_at IS NULL
		GROUP BY tg.id, tg.name ORDER BY tg.name`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.TagCount
	for rows.Next() {
		var tc model.TagCount
		if err := rows.Scan(&tc.ID, &tc.Name, &tc.Count); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// RenameTag renames oldName to newName. When a tag named newName already exists,
// the old tag's task links move to it and the old tag definition is removed, so
// renaming never creates duplicate tags on the same task.
func (s *SQLite) RenameTag(oldName, newName string) error {
	oldName, newName = strings.TrimSpace(oldName), strings.TrimSpace(newName)
	if newName == "" {
		return ErrEmptyTagName
	}
	if oldName == newName {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit
	var oldID int64
	err = tx.QueryRow(`SELECT id FROM tags WHERE name = ?`, oldName).Scan(&oldID)
	if errors.Is(err, sql.ErrNoRows) {
		return &ErrTagNotFound{Name: oldName}
	}
	if err != nil {
		return err
	}
	var newID int64
	err = tx.QueryRow(`SELECT id FROM tags WHERE name = ?`, newName).Scan(&newID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.Exec(`UPDATE tags SET name = ? WHERE id = ?`, newName, oldID); err != nil {
			return err
		}
	case err != nil:
		return err
	default:
		// Merge into the existing target tag; task_tags has a (task_id, tag_id)
		// primary key, so INSERT OR IGNORE drops links that already exist.
		if _, err := tx.Exec(`INSERT OR IGNORE INTO task_tags (task_id, tag_id)
			SELECT task_id, ? FROM task_tags WHERE tag_id = ?`, newID, oldID); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM tags WHERE id = ?`, oldID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteTag removes a tag; task_tags cascade. The IDs of tasks that carried it
// are returned so the UI can restore the links if the user undoes the deletion.
func (s *SQLite) DeleteTag(name string) ([]int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit
	var tagID int64
	err = tx.QueryRow(`SELECT id FROM tags WHERE name = ?`, name).Scan(&tagID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &ErrTagNotFound{Name: name}
	}
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT tt.task_id FROM task_tags tt
		JOIN tasks t ON t.id = tt.task_id AND t.deleted_at IS NULL WHERE tt.tag_id = ?`, tagID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	if _, err := tx.Exec(`DELETE FROM tags WHERE id = ?`, tagID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return ids, nil
}

// AttachTag links a task to a tag named name, creating the tag if needed.
func (s *SQLite) AttachTag(taskID int64, name string) error {
	if strings.TrimSpace(name) == "" {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // no-op after Commit
	if err := attachTagsTx(tx, taskID, []string{name}); err != nil {
		return err
	}
	return tx.Commit()
}

func attachTagsTx(tx *sql.Tx, taskID int64, names []string) error {
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		var tagID int64
		err := tx.QueryRow(`SELECT id FROM tags WHERE name = ?`, name).Scan(&tagID)
		if errors.Is(err, sql.ErrNoRows) {
			res, err := tx.Exec(`INSERT INTO tags (name) VALUES (?)`, name)
			if err != nil {
				return err
			}
			tagID, err = res.LastInsertId()
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO task_tags (task_id, tag_id) VALUES (?,?)`, taskID, tagID); err != nil {
			return err
		}
	}
	return nil
}

// DetachTag removes a task-to-tag link.
func (s *SQLite) DetachTag(taskID int64, name string) error {
	_, err := s.db.Exec(`DELETE FROM task_tags WHERE tag_id = (SELECT id FROM tags WHERE name = ?) AND task_id = ?`,
		name, taskID)
	return err
}

// Due returns un-reminded tasks whose reminder time has arrived.
