// Package project — проекты: описание в Markdown, темы внутри проекта и
// задачи проекта. Задачи проектов не связаны с разделом «Задачи»
// (domain/task): у них свои поля — тема, порядок, приоритет, срок.
package project

import (
	"crypto/rand"
	"errors"
	"fmt"
	"time"
)

type (
	ProjectID string
	TopicID   string
	TaskID    string
)

// Status статус проекта. Архив — тоже статус: архивные проекты не видны в
// общем списке, но ничего не удаляется.
type Status string

const (
	StatusActive   Status = "active"
	StatusPaused   Status = "paused"
	StatusDone     Status = "done"
	StatusArchived Status = "archived"
)

// Color метка проекта в списке и на карточке.
type Color string

const DefaultColor Color = "blue"

// TaskStatus статус задачи проекта — тот же набор, что у общих задач.
type TaskStatus string

const (
	TaskTodo       TaskStatus = "todo"
	TaskInProgress TaskStatus = "in_progress"
	TaskDone       TaskStatus = "done"
)

type Priority string

const PriorityNormal Priority = "normal"

// Перечисления для валидатора: параметры тега — литералы, поэтому те же
// списки стоят в тегах DTO (dto.go) и в CHECK миграции 000008. Новое
// значение нужно добавить во все три места.
const (
	statusRule     = "oneof=active paused done archived"
	taskStatusRule = "oneof=todo in_progress done"
)

// PositionStep шаг позиций: новая тема или задача встает в конец списка на
// шаг дальше последней, между соседями остается место для перестановки.
const PositionStep = 1024

var (
	// ErrNotFound проекта нет либо он чужой — снаружи неразличимо (IDOR).
	ErrNotFound      = errors.New("project not found")
	ErrTopicNotFound = errors.New("project topic not found")
	ErrTaskNotFound  = errors.New("project task not found")
	// ErrNameTaken название проекта уже занято у владельца.
	ErrNameTaken = errors.New("project name taken")
	// ErrTopicNameTaken название темы уже занято в проекте.
	ErrTopicNameTaken = errors.New("project topic name taken")
)

// TaskCounts счетчики задач проекта для прогресса и карточки списка.
// Overdue — срок раньше сегодняшнего дня и задача не выполнена.
type TaskCounts struct {
	Total   int `json:"total"`
	Done    int `json:"done"`
	Overdue int `json:"overdue"`
}

// Project проект (агрегат). OwnerID в payload не уходит: владелец всегда
// берется из сессии.
type Project struct {
	ID          ProjectID  `json:"id"`
	OwnerID     string     `json:"-"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Status      Status     `json:"status"`
	Color       Color      `json:"color"`
	Tasks       TaskCounts `json:"tasks"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Summary проект в списке: вместо описания целиком — его начало, по которому
// клиент строит выдержку для карточки. Описание бывает до 100 000 символов,
// гонять его в списке незачем.
type Summary struct {
	ID        ProjectID  `json:"id"`
	Name      string     `json:"name"`
	Summary   string     `json:"summary"`
	Status    Status     `json:"status"`
	Color     Color      `json:"color"`
	Tasks     TaskCounts `json:"tasks"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// SummaryLength сколько символов описания уходит в список.
const SummaryLength = 300

type Topic struct {
	ID        TopicID   `json:"id"`
	ProjectID ProjectID `json:"project_id"`
	OwnerID   string    `json:"-"`
	Name      string    `json:"name"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Task задача проекта. TopicID nil — «Без темы»; DueOn nil — без срока.
type Task struct {
	ID          TaskID     `json:"id"`
	ProjectID   ProjectID  `json:"project_id"`
	OwnerID     string     `json:"-"`
	TopicID     *TopicID   `json:"topic_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      TaskStatus `json:"status"`
	Priority    Priority   `json:"priority"`
	DueOn       *string    `json:"due_on"`
	Position    int        `json:"position"`
	CompletedAt *time.Time `json:"completed_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// TaskItem задача в списке проекта: без описания, только признак, что оно
// есть, — строке списка текст не нужен.
type TaskItem struct {
	ID             TaskID     `json:"id"`
	TopicID        *TopicID   `json:"topic_id"`
	Title          string     `json:"title"`
	HasDescription bool       `json:"has_description"`
	Status         TaskStatus `json:"status"`
	Priority       Priority   `json:"priority"`
	DueOn          *string    `json:"due_on"`
	Position       int        `json:"position"`
	CompletedAt    *time.Time `json:"completed_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// NewProject создает проект. Время в UTC — наружу оно уходит в ISO 8601.
func NewProject(ownerID, name, description string, status Status, color Color) *Project {
	now := time.Now().UTC()
	return &Project{
		ID:          ProjectID(newID()),
		OwnerID:     ownerID,
		Name:        name,
		Description: description,
		Status:      status,
		Color:       color,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// NewTopic создает тему; позицию в конце списка ставит хранилище.
func NewTopic(ownerID string, projectID ProjectID, name string) *Topic {
	now := time.Now().UTC()
	return &Topic{
		ID:        TopicID(newID()),
		ProjectID: projectID,
		OwnerID:   ownerID,
		Name:      name,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// NewTask создает задачу; позицию в конце темы ставит хранилище.
func NewTask(ownerID string, projectID ProjectID, dto CreateTaskDTO) *Task {
	now := time.Now().UTC()
	t := &Task{
		ID:          TaskID(newID()),
		ProjectID:   projectID,
		OwnerID:     ownerID,
		TopicID:     dto.TopicID,
		Title:       dto.Title,
		Description: dto.Description,
		Priority:    *dto.Priority,
		DueOn:       dto.DueOn,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	t.SetStatus(*dto.Status, now)
	return t
}

// SetStatus меняет статус и ведет completed_at: время ставится при переходе
// в done и снимается при выходе из него. Повторный done время не сдвигает.
func (t *Task) SetStatus(status TaskStatus, now time.Time) {
	switch {
	case status == TaskDone && t.CompletedAt == nil:
		done := now.UTC()
		t.CompletedAt = &done
	case status != TaskDone:
		t.CompletedAt = nil
	}
	t.Status = status
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
