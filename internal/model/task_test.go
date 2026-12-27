package model

import (
	"testing"
	"time"
)

func TestValidate(t *testing.T) {
	if err := (&Task{Title: "写周报", Quadrant: Q1}).Validate(); err != nil {
		t.Fatalf("a valid task failed: %v", err)
	}
	if err := (&Task{Quadrant: Q1}).Validate(); err != ErrEmptyTitle {
		t.Fatalf("an empty title gave %v, want ErrEmptyTitle", err)
	}
	if err := (&Task{Title: "写周报", Quadrant: QNone}).Validate(); err != ErrBadQuadrant {
		t.Fatalf("QNone gave %v, want ErrBadQuadrant", err)
	}
	if err := (&Task{Title: "写周报", Quadrant: Quadrant(9)}).Validate(); err != ErrBadQuadrant {
		t.Fatalf("an out-of-range quadrant gave %v, want ErrBadQuadrant", err)
	}
}

func TestTouch(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	task := &Task{Title: "写周报", Quadrant: Q1}
	task.Touch(now)
	if !task.UpdatedAt.Equal(now) {
		t.Fatalf("UpdatedAt = %v, want %v", task.UpdatedAt, now)
	}
	if task.CompletedAt != nil {
		t.Fatal("CompletedAt is set before the task is done")
	}

	task.Done = true
	task.Touch(now.Add(time.Hour))
	if task.CompletedAt == nil || !task.CompletedAt.Equal(now.Add(time.Hour)) {
		t.Fatalf("CompletedAt = %v, want the done time", task.CompletedAt)
	}

	task.Done = false
	task.Touch(now.Add(2 * time.Hour))
	if task.CompletedAt != nil {
		t.Fatal("CompletedAt is kept after flipping back to not done")
	}
}
