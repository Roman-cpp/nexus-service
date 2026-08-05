package task

import (
	"crypto/rand"
	"fmt"
	"time"
)

// TaskID идентификатор задачи
type TaskID string

// Status статус задачи
type Status string

const (
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
)

// Valid проверяет статус. Сравнение точное, без нормализации регистра:
// "DONE" — не статус, а ошибка ввода.
func (s Status) Valid() bool {
	switch s {
	case StatusTodo, StatusInProgress, StatusDone:
		return true
	}
	return false
}

// Task задача пользователя (агрегат).
// OwnerID в payload не уходит: владелец всегда берется из сессии.
type Task struct {
	ID          TaskID    `json:"id"`
	OwnerID     string    `json:"-"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      Status    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Counts счетчики задач по статусам. Считаются по всем задачам пользователя,
// без учета фильтра и страницы: чипы-фильтры на фронте показывают счетчики
// всех статусов сразу, посчитать их из отфильтрованной страницы невозможно.
type Counts struct {
	Total      int `json:"total"`
	Todo       int `json:"todo"`
	InProgress int `json:"in_progress"`
	Done       int `json:"done"`
}

// NewTask создает задачу. Время в UTC — в ответе оно уходит как ISO 8601 с зоной.
func NewTask(ownerID, title, description string, status Status) *Task {
	now := time.Now().UTC()
	return &Task{
		ID:          newID(),
		OwnerID:     ownerID,
		Title:       title,
		Description: description,
		Status:      status,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func newID() TaskID {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return TaskID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}
