package project

import "context"

// Repository хранилище проектов, тем и задач. Везде фильтр по владельцу:
// чужое — «не найдено», а не «запрещено».
type Repository interface {
	// List — проекты со счетчиками задач, новые сверху.
	List(ctx context.Context, ownerID string, filter ListFilter) ([]*Summary, error)
	// Get — проект со счетчиками; today — «сегодня» для просроченных.
	Get(ctx context.Context, ownerID string, id ProjectID, today string) (*Project, error)
	// Create и Update — ErrNameTaken, если название уже занято.
	Create(ctx context.Context, p *Project) error
	Update(ctx context.Context, p *Project) error
	// Delete удаляет проект вместе с темами и задачами.
	Delete(ctx context.Context, ownerID string, id ProjectID) error

	// ListTopics — темы проекта по порядку.
	ListTopics(ctx context.Context, ownerID string, projectID ProjectID) ([]*Topic, error)
	GetTopic(ctx context.Context, ownerID string, projectID ProjectID, id TopicID) (*Topic, error)
	// CreateTopic ставит тему в конец списка и пишет позицию в t.
	// ErrTopicNameTaken, если в проекте такая тема уже есть.
	CreateTopic(ctx context.Context, t *Topic) error
	UpdateTopic(ctx context.Context, t *Topic) error
	MoveTopic(ctx context.Context, ownerID string, projectID ProjectID, id TopicID, place Placement[TopicID]) error
	// DeleteTopic удаляет тему; ее задачи уходят в «Без темы», а с
	// withTasks — удаляются. Одной транзакцией.
	DeleteTopic(ctx context.Context, ownerID string, projectID ProjectID, id TopicID, withTasks bool) error

	// ListTasks — задачи проекта без описаний, по темам и позициям.
	ListTasks(ctx context.Context, ownerID string, projectID ProjectID, filter TaskFilter) ([]*TaskItem, error)
	// TaskSlots — порядок задач одной темы (nil — «Без темы»).
	TaskSlots(ctx context.Context, ownerID string, projectID ProjectID, topicID *TopicID) ([]Slot[TaskID], error)
	GetTask(ctx context.Context, ownerID string, projectID ProjectID, id TaskID) (*Task, error)
	// CreateTask ставит задачу в конец темы и пишет позицию в t.
	CreateTask(ctx context.Context, t *Task) error
	// UpdateTask пишет поля задачи. fromProject — проект, в котором задача
	// лежит сейчас; toEnd — тема или проект сменились, и задача встает в
	// конец новой темы.
	UpdateTask(ctx context.Context, t *Task, fromProject ProjectID, toEnd bool) error
	// MoveTask переносит задачу в тему topicID на позицию place.
	MoveTask(ctx context.Context, ownerID string, projectID ProjectID, id TaskID, topicID *TopicID, place Placement[TaskID]) error
	DeleteTask(ctx context.Context, ownerID string, projectID ProjectID, id TaskID) error
}

// Service бизнес-логика проектов.
type Service interface {
	List(ctx context.Context, ownerID string, filter ListFilter) ([]*Summary, error)
	Get(ctx context.Context, ownerID string, id ProjectID, today string) (*Project, error)
	Create(ctx context.Context, ownerID string, dto CreateProjectDTO) (*Project, error)
	Update(ctx context.Context, ownerID string, id ProjectID, dto UpdateProjectDTO, today string) (*Project, error)
	Delete(ctx context.Context, ownerID string, id ProjectID) error

	ListTopics(ctx context.Context, ownerID string, projectID ProjectID) ([]*Topic, error)
	CreateTopic(ctx context.Context, ownerID string, projectID ProjectID, dto CreateTopicDTO) (*Topic, error)
	UpdateTopic(ctx context.Context, ownerID string, projectID ProjectID, id TopicID, dto UpdateTopicDTO) (*Topic, error)
	MoveTopic(ctx context.Context, ownerID string, projectID ProjectID, id TopicID, dto MoveTopicDTO) (*Topic, error)
	DeleteTopic(ctx context.Context, ownerID string, projectID ProjectID, id TopicID, withTasks bool) error

	ListTasks(ctx context.Context, ownerID string, projectID ProjectID, filter TaskFilter) ([]*TaskItem, error)
	GetTask(ctx context.Context, ownerID string, projectID ProjectID, id TaskID) (*Task, error)
	CreateTask(ctx context.Context, ownerID string, projectID ProjectID, dto CreateTaskDTO) (*Task, error)
	UpdateTask(ctx context.Context, ownerID string, projectID ProjectID, id TaskID, dto UpdateTaskDTO) (*Task, error)
	MoveTask(ctx context.Context, ownerID string, projectID ProjectID, id TaskID, dto MoveTaskDTO) (*Task, error)
	DeleteTask(ctx context.Context, ownerID string, projectID ProjectID, id TaskID) error
}
