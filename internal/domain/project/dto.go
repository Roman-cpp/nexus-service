package project

import (
	"bytes"
	"encoding/json"
	"strings"

	"nexus/internal/domain/calendar"
	"nexus/pkg/validation"
)

// Nullable поле PATCH, которое можно не только не передать или задать, но и
// очистить: тема задачи (null — «Без темы») и срок (null — без срока).
// Set false — поле не передано и не меняется; Set true и Value nil — очистить.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON вызывается только для присутствующего ключа — отсюда Set.
func (n *Nullable[T]) UnmarshalJSON(b []byte) error {
	n.Set = true
	if bytes.Equal(b, []byte("null")) {
		n.Value = nil
		return nil
	}
	return json.Unmarshal(b, &n.Value)
}

type CreateProjectDTO struct {
	Name        string `field:"name" validate:"required,notblank,max=200" msg:"required=Название обязательно;notblank=Название обязательно"`
	Description string `field:"description" validate:"max=100000"`
	// nil — не передано; Normalize подставит значение по умолчанию
	Status *Status `field:"status" validate:"required,oneof=active paused done archived"`
	Color  *Color  `field:"color" validate:"required,oneof=gray blue green yellow orange red purple"`
}

// UpdateProjectDTO частичное обновление: nil — поле не меняется.
type UpdateProjectDTO struct {
	Name        *string `field:"name" validate:"omitnil,notblank,max=200" msg:"notblank=Название обязательно"`
	Description *string `field:"description" validate:"omitnil,max=100000"`
	Status      *Status `field:"status" validate:"omitnil,oneof=active paused done archived"`
	Color       *Color  `field:"color" validate:"omitnil,oneof=gray blue green yellow orange red purple"`
}

type CreateTopicDTO struct {
	Name string `field:"name" validate:"required,notblank,max=100" msg:"required=Название обязательно;notblank=Название обязательно"`
}

type UpdateTopicDTO struct {
	Name *string `field:"name" validate:"omitnil,notblank,max=100" msg:"notblank=Название обязательно"`
}

type CreateTaskDTO struct {
	Title       string `field:"title" validate:"required,notblank,max=200" msg:"required=Название обязательно;notblank=Название обязательно"`
	Description string `field:"description" validate:"max=20000"`
	// nil — «Без темы»
	TopicID  *TopicID    `field:"topic_id" validate:"omitnil,uuid"`
	Status   *TaskStatus `field:"status" validate:"required,oneof=todo in_progress done"`
	Priority *Priority   `field:"priority" validate:"required,oneof=low normal high"`
	// nil — без срока
	DueOn *string `field:"due_on"`
}

type UpdateTaskDTO struct {
	Title       *string     `field:"title" validate:"omitnil,notblank,max=200" msg:"notblank=Название обязательно"`
	Description *string     `field:"description" validate:"omitnil,max=20000"`
	Status      *TaskStatus `field:"status" validate:"omitnil,oneof=todo in_progress done"`
	Priority    *Priority   `field:"priority" validate:"omitnil,oneof=low normal high"`
	// перенос в другой проект: тема сбрасывается в «Без темы», если в том
	// же запросе не выбрана тема нового проекта
	ProjectID *ProjectID `field:"project_id" validate:"omitnil,uuid"`
	// проверяются в Validate: тегами Nullable не описать
	TopicID Nullable[TopicID] `validate:"-"`
	DueOn   Nullable[string]  `validate:"-"`
}

// MoveTopicDTO новое место темы: после AfterID, nil — в начало.
type MoveTopicDTO struct {
	AfterID *TopicID
}

// MoveTaskDTO новое место задачи: тема (nil — «Без темы») и сосед, после
// которого она встает (nil — в начало темы).
type MoveTaskDTO struct {
	TopicID *TopicID
	AfterID *TaskID
}

// ListFilter статусы проектов в списке. Пусто — все, кроме архивных.
type ListFilter struct {
	Statuses []Status
	// Today «сегодня» для счетчика просроченных — день пользователя, а не
	// сервера: в полночь по Москве на сервере в UTC еще вчера.
	Today string
}

// TaskFilter фильтр задач проекта; nil — без фильтра.
type TaskFilter struct {
	Status  *TaskStatus
	TopicID Nullable[TopicID]
}

// ParseStatuses разбирает статусы проектов из query: через запятую или all.
func ParseStatuses(raw string) ([]Status, error) {
	raw = strings.TrimSpace(raw)
	switch raw {
	case "":
		return nil, nil
	case "all":
		return []Status{StatusActive, StatusPaused, StatusDone, StatusArchived}, nil
	}
	var out []Status
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if err := validation.Var(part, "status", statusRule); err != nil {
			return nil, err
		}
		out = append(out, Status(part))
	}
	return out, nil
}

// ParseTaskStatus разбирает статус задачи из query-параметра.
func ParseTaskStatus(raw string) (TaskStatus, error) {
	if err := validation.Var(raw, "status", taskStatusRule); err != nil {
		return "", err
	}
	return TaskStatus(raw), nil
}

// ParseDay проверяет день YYYY-MM-DD — для «сегодня» в query.
func ParseDay(path, raw string) (string, error) {
	d, err := calendar.ParseDate(path, raw)
	return string(d), err
}

// Normalize приводит поля к виду хранения и подставляет значения по
// умолчанию. Вызывается до Validate — длина проверяется по нормализованному.
func (dto *CreateProjectDTO) Normalize() {
	dto.Name = normalizeLine(dto.Name)
	dto.Description = normalizeText(dto.Description)
	if dto.Status == nil {
		s := StatusActive
		dto.Status = &s
	}
	if dto.Color == nil {
		c := DefaultColor
		dto.Color = &c
	}
}

func (dto CreateProjectDTO) Validate() error { return validation.Struct(dto) }

func (dto *UpdateProjectDTO) Normalize() {
	dto.Name = mapPtr(dto.Name, normalizeLine)
	dto.Description = mapPtr(dto.Description, normalizeText)
}

func (dto UpdateProjectDTO) Validate() error {
	if dto.Name == nil && dto.Description == nil && dto.Status == nil && dto.Color == nil {
		return validation.New("body", "Нужно передать хотя бы одно поле: name, description, status, color")
	}
	return validation.Struct(dto)
}

func (dto *CreateTopicDTO) Normalize() { dto.Name = normalizeLine(dto.Name) }

func (dto CreateTopicDTO) Validate() error { return validation.Struct(dto) }

func (dto *UpdateTopicDTO) Normalize() { dto.Name = mapPtr(dto.Name, normalizeLine) }

func (dto UpdateTopicDTO) Validate() error {
	if dto.Name == nil {
		return validation.New("body", "Нужно передать поле name")
	}
	return validation.Struct(dto)
}

func (dto *CreateTaskDTO) Normalize() {
	dto.Title = normalizeLine(dto.Title)
	dto.Description = normalizeText(dto.Description)
	dto.DueOn = mapPtr(dto.DueOn, strings.TrimSpace)
	if dto.Status == nil {
		s := TaskTodo
		dto.Status = &s
	}
	if dto.Priority == nil {
		p := PriorityNormal
		dto.Priority = &p
	}
}

func (dto CreateTaskDTO) Validate() error {
	var errs validation.Errors
	if err := validation.Struct(dto); err != nil {
		fe, ok := err.(validation.Errors)
		if !ok {
			return err
		}
		errs = append(errs, fe...)
	}
	errs = append(errs, dueOnErrors(dto.DueOn)...)
	if len(errs) > 0 {
		return errs
	}
	return nil
}

func (dto *UpdateTaskDTO) Normalize() {
	dto.Title = mapPtr(dto.Title, normalizeLine)
	dto.Description = mapPtr(dto.Description, normalizeText)
	dto.DueOn.Value = mapPtr(dto.DueOn.Value, strings.TrimSpace)
}

func (dto UpdateTaskDTO) Validate() error {
	if dto.Title == nil && dto.Description == nil && dto.Status == nil &&
		dto.Priority == nil && dto.ProjectID == nil && !dto.TopicID.Set && !dto.DueOn.Set {
		return validation.New("body", "Нужно передать хотя бы одно поле: title, description, status, priority, topic_id, due_on, project_id")
	}
	var errs validation.Errors
	if err := validation.Struct(dto); err != nil {
		fe, ok := err.(validation.Errors)
		if !ok {
			return err
		}
		errs = append(errs, fe...)
	}
	if dto.TopicID.Value != nil {
		if err := validation.Var(string(*dto.TopicID.Value), "topic_id", "uuid"); err != nil {
			if fe, ok := err.(validation.Errors); ok {
				errs = append(errs, fe...)
			}
		}
	}
	errs = append(errs, dueOnErrors(dto.DueOn.Value)...)
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// dueOnErrors проверяет срок: nil — срока нет, это не ошибка.
func dueOnErrors(day *string) validation.Errors {
	if day == nil {
		return nil
	}
	if _, err := calendar.ParseDate("due_on", *day); err != nil {
		if fe, ok := err.(validation.Errors); ok {
			return fe
		}
		return validation.New("due_on", "Некорректная дата")
	}
	return nil
}

// normalizeLine — для названий: без управляющих символов и пробелов по краям.
func normalizeLine(s string) string {
	return strings.TrimSpace(validation.StripControl(s))
}

// normalizeText — для описаний в Markdown: переводы строк и табы остаются.
func normalizeText(s string) string {
	return strings.TrimSpace(validation.StripControl(s))
}

func mapPtr[T any](p *T, fn func(T) T) *T {
	if p == nil {
		return nil
	}
	v := fn(*p)
	return &v
}
