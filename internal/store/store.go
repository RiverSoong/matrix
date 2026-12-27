// Package store persists tasks and tags in a local SQLite database. The
// repository interface keeps the UI decoupled from the driver and lets tests
// run against a temporary in-memory database.
package store

import (
	"errors"
	"fmt"
	"time"

	"github.com/riversoong/matrix/internal/model"
)

// Repository is the persistence contract the UI depends on.
type Repository interface {
	// List returns the tasks of one quadrant, ordered by Position then ID.
	List(q model.Quadrant) ([]model.Task, error)
	// All returns every task, ordered by quadrant then position.
	All() ([]model.Task, error)
	// Get returns one task by id, or ErrNotFound.
	Get(id int64) (model.Task, error)
	// Create stores a new task and fills in its ID and timestamps.
	Create(t *model.Task) error
	// CreateAtEnd atomically appends a task with tags to the end of its quadrant.
	CreateAtEnd(t *model.Task, tags []string) error
	// BatchCreate stores all tasks atomically, each appended to its quadrant.
	BatchCreate(tasks []*model.Task) error
	// Update overwrites an existing task's editable fields.
	Update(t *model.Task) error
	// Delete moves a task to the trash, keeping its tag links so it can be restored.
	Delete(id int64) error
	// Trash returns every deleted task ordered by deletion time, newest first.
	Trash() ([]model.Task, error)
	// RestoreTask takes a task out of the trash with its original ID and tags.
	RestoreTask(id int64) error
	// PurgeTask permanently deletes one task from the trash.
	PurgeTask(id int64) error
	// EmptyTrash permanently deletes every task in the trash.
	EmptyTrash() error
	// PurgeTrashBefore permanently deletes tasks deleted before cutoff and
	// returns how many were removed.
	PurgeTrashBefore(cutoff time.Time) (int, error)
	// SetDone flips the done flag and records/clears the completion time.
	SetDone(id int64, done bool, now time.Time) error
	// Move relocates a task to another quadrant at the given position.
	Move(id int64, q model.Quadrant, position float64) error
	// MoveAtEnd atomically relocates a task to the end of q.
	MoveAtEnd(id int64, q model.Quadrant) error
	// Search returns tasks whose title or notes contain query (case-folded),
	// optionally narrowed to a quadrant and/or tag.
	Search(query string, q model.Quadrant, tag string) ([]model.Task, error)
	// Tags returns every tag, ordered by name.
	Tags() ([]model.Tag, error)
	// TagCounts returns every tag with the number of tasks carrying it.
	TagCounts() ([]model.TagCount, error)
	// RenameTag renames a tag, merging its task links when newName already exists.
	RenameTag(oldName, newName string) error
	// DeleteTag removes a tag and its task links, returning the affected task IDs
	// so the caller can offer an Undo.
	DeleteTag(name string) ([]int64, error)
	// AttachTag links a task to a tag, creating the tag when needed.
	AttachTag(taskID int64, name string) error
	// DetachTag removes a task-to-tag link.
	DetachTag(taskID int64, name string) error
	// Due returns tasks whose reminder time has arrived and that have not been
	// reminded yet, ordered by RemindAt.
	Due(now time.Time) ([]model.Task, error)
	// ClaimDue atomically returns due tasks and marks them reminded.
	ClaimDue(now time.Time) ([]model.Task, error)
	// MarkReminded flags a task's reminder as delivered.
	MarkReminded(id int64) error
	// Setting returns a persisted preference value, or "" when key is unset.
	Setting(key string) (string, error)
	// SetSetting persists a preference value.
	SetSetting(key, value string) error
	// Close releases the underlying database handle.
	Close() error
}

// TrashRetention is how long deleted tasks stay in the trash before they are
// permanently removed.
const TrashRetention = 30 * 24 * time.Hour

// ErrNotFound is returned by Get when no task carries the given id.
type ErrNotFound struct{ ID int64 }

func (e *ErrNotFound) Error() string { return fmt.Sprintf("store: task %d not found", e.ID) }

// ErrEmptyTagName is returned when renaming a tag to a blank name.
var ErrEmptyTagName = errors.New("store: tag name must not be empty")

// ErrTagNotFound is returned when maintaining a tag that no longer exists.
type ErrTagNotFound struct{ Name string }

func (e *ErrTagNotFound) Error() string { return "store: tag not found: " + e.Name }
