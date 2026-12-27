// Package model holds the domain types of the Eisenhower Matrix: tasks, the
// four quadrants and tags. It has no dependency on the UI framework or the
// database driver, so it stays trivially testable.
package model

import (
	"errors"
	"strings"
	"time"
)

// Quadrant is one of the four cells of the Eisenhower Matrix. The zero value is
// QNone, which is never a valid task quadrant.
type Quadrant int

const (
	QNone Quadrant = iota
	// Q1 is urgent and important: do it now.
	Q1
	// Q2 is important but not urgent: schedule it.
	Q2
	// Q3 is urgent but not important: delegate it.
	Q3
	// Q4 is neither urgent nor important: delete it.
	Q4
)

// Quadrants lists the four real quadrants in board order.
var Quadrants = []Quadrant{Q1, Q2, Q3, Q4}

// Valid reports whether q is one of the four quadrants.
func (q Quadrant) Valid() bool { return q >= Q1 && q <= Q4 }

// Task is a single item on the matrix.
type Task struct {
	ID          int64
	Title       string
	Notes       string
	Quadrant    Quadrant
	Done        bool
	Due         *time.Time // nil when the task has no deadline
	RemindAt    *time.Time // nil when no reminder is set
	Reminded    bool       // a reminder was already delivered
	Position    float64    // order within the quadrant
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CompletedAt *time.Time
	DeletedAt   *time.Time // non-nil when the task sits in the trash
	Tags        []Tag
}

// Tag is a user-defined label that can be attached to many tasks.
type Tag struct {
	ID   int64
	Name string
}

// TagCount is a tag together with the number of tasks carrying it.
type TagCount struct {
	Tag
	Count int
}

// ErrEmptyTitle is returned when a task is created or updated without a title.
var ErrEmptyTitle = errors.New("model: task title must not be empty")

// ErrBadQuadrant is returned when a quadrant is outside Q1..Q4.
var ErrBadQuadrant = errors.New("model: invalid quadrant")

// Validate checks the fields a task must satisfy before it is stored.
func (t *Task) Validate() error {
	t.Title = strings.TrimSpace(t.Title)
	if len(t.Title) == 0 {
		return ErrEmptyTitle
	}
	if !t.Quadrant.Valid() {
		return ErrBadQuadrant
	}
	return nil
}

// Touch stamps UpdatedAt to now and, when the task flips to done, records the
// completion time (and clears it again when flipped back to not done).
func (t *Task) Touch(now time.Time) {
	t.UpdatedAt = now
	if t.Done {
		if t.CompletedAt == nil {
			completed := now
			t.CompletedAt = &completed
		}
	} else {
		t.CompletedAt = nil
	}
}
