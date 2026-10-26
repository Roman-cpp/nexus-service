package project

import (
	"testing"
	"time"
)

func TestSetStatusCompletedAt(t *testing.T) {
	first := time.Date(2026, 10, 22, 10, 0, 0, 0, time.UTC)
	later := first.Add(time.Hour)

	task := &Task{Status: TaskTodo}

	task.SetStatus(TaskDone, first)
	if task.CompletedAt == nil || !task.CompletedAt.Equal(first) {
		t.Fatalf("done: completed_at = %v, want %v", task.CompletedAt, first)
	}

	// повторный done время не сдвигает
	task.SetStatus(TaskDone, later)
	if !task.CompletedAt.Equal(first) {
		t.Fatalf("repeated done moved completed_at to %v", task.CompletedAt)
	}

	task.SetStatus(TaskInProgress, later)
	if task.CompletedAt != nil {
		t.Fatalf("leaving done must clear completed_at, got %v", task.CompletedAt)
	}

	task.SetStatus(TaskDone, later)
	if !task.CompletedAt.Equal(later) {
		t.Fatalf("done again: completed_at = %v, want %v", task.CompletedAt, later)
	}
}
