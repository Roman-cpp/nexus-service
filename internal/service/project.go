package service

import (
	"context"
	"errors"
	"log"
	"time"

	"nexus/internal/domain/project"
	"nexus/pkg/validation"
)

// ProjectService бизнес-логика проектов: то, чего не проверить базой, —
// тема задачи из того же проекта, перенос задачи между проектами, место
// новой темы и задачи в конце списка.
type ProjectService struct {
	repo project.Repository
}

func NewProjectService(repo project.Repository) *ProjectService {
	return &ProjectService{repo: repo}
}

func (s *ProjectService) List(ctx context.Context, ownerID string, filter project.ListFilter) ([]*project.Summary, error) {
	return s.repo.List(ctx, ownerID, filter)
}

func (s *ProjectService) Get(ctx context.Context, ownerID string, id project.ProjectID, today string) (*project.Project, error) {
	return s.repo.Get(ctx, ownerID, id, today)
}

func (s *ProjectService) Create(ctx context.Context, ownerID string, dto project.CreateProjectDTO) (*project.Project, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	p := project.NewProject(ownerID, dto.Name, dto.Description, *dto.Status, *dto.Color)
	if err := s.repo.Create(ctx, p); err != nil {
		return nil, err
	}
	logProject("created", ownerID, string(p.ID))
	return p, nil
}

// Update частично правит проект. Статус меняет только пользователь: когда
// все задачи выполнены, сервис его не трогает (ТЗ §8.1).
func (s *ProjectService) Update(ctx context.Context, ownerID string, id project.ProjectID, dto project.UpdateProjectDTO, today string) (*project.Project, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	p, err := s.repo.Get(ctx, ownerID, id, today)
	if err != nil {
		return nil, err
	}
	if dto.Name != nil {
		p.Name = *dto.Name
	}
	if dto.Description != nil {
		p.Description = *dto.Description
	}
	if dto.Status != nil {
		p.Status = *dto.Status
	}
	if dto.Color != nil {
		p.Color = *dto.Color
	}
	p.UpdatedAt = time.Now().UTC()
	if err := s.repo.Update(ctx, p); err != nil {
		return nil, err
	}
	logProject("updated", ownerID, string(p.ID))
	return p, nil
}

// Delete идемпотентен, как у задач: фронт удаляет оптимистично.
func (s *ProjectService) Delete(ctx context.Context, ownerID string, id project.ProjectID) error {
	if err := s.repo.Delete(ctx, ownerID, id); err != nil && !errors.Is(err, project.ErrNotFound) {
		return err
	}
	logProject("deleted", ownerID, string(id))
	return nil
}

func (s *ProjectService) ListTopics(ctx context.Context, ownerID string, projectID project.ProjectID) ([]*project.Topic, error) {
	if err := s.requireProject(ctx, ownerID, projectID); err != nil {
		return nil, err
	}
	return s.repo.ListTopics(ctx, ownerID, projectID)
}

func (s *ProjectService) CreateTopic(ctx context.Context, ownerID string, projectID project.ProjectID, dto project.CreateTopicDTO) (*project.Topic, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	if err := s.requireProject(ctx, ownerID, projectID); err != nil {
		return nil, err
	}
	t := project.NewTopic(ownerID, projectID, dto.Name)
	if err := s.repo.CreateTopic(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *ProjectService) UpdateTopic(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TopicID, dto project.UpdateTopicDTO) (*project.Topic, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	t, err := s.repo.GetTopic(ctx, ownerID, projectID, id)
	if err != nil {
		return nil, err
	}
	t.Name = *dto.Name
	t.UpdatedAt = time.Now().UTC()
	if err := s.repo.UpdateTopic(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

func (s *ProjectService) MoveTopic(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TopicID, dto project.MoveTopicDTO) (*project.Topic, error) {
	t, err := s.repo.GetTopic(ctx, ownerID, projectID, id)
	if err != nil {
		return nil, err
	}
	topics, err := s.repo.ListTopics(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	slots := make([]project.Slot[project.TopicID], len(topics))
	for i, topic := range topics {
		slots[i] = project.Slot[project.TopicID]{ID: topic.ID, Position: topic.Position}
	}
	place, err := project.Place(slots, id, dto.AfterID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.MoveTopic(ctx, ownerID, projectID, id, place); err != nil {
		return nil, err
	}
	t.Position = place.Position
	return t, nil
}

func (s *ProjectService) DeleteTopic(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TopicID, withTasks bool) error {
	err := s.repo.DeleteTopic(ctx, ownerID, projectID, id, withTasks)
	if err != nil && !errors.Is(err, project.ErrTopicNotFound) {
		return err
	}
	return nil
}

func (s *ProjectService) ListTasks(ctx context.Context, ownerID string, projectID project.ProjectID, filter project.TaskFilter) ([]*project.TaskItem, error) {
	if err := s.requireProject(ctx, ownerID, projectID); err != nil {
		return nil, err
	}
	return s.repo.ListTasks(ctx, ownerID, projectID, filter)
}

func (s *ProjectService) GetTask(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TaskID) (*project.Task, error) {
	return s.repo.GetTask(ctx, ownerID, projectID, id)
}

func (s *ProjectService) CreateTask(ctx context.Context, ownerID string, projectID project.ProjectID, dto project.CreateTaskDTO) (*project.Task, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	if err := s.requireProject(ctx, ownerID, projectID); err != nil {
		return nil, err
	}
	if err := s.requireTopic(ctx, ownerID, projectID, dto.TopicID); err != nil {
		return nil, err
	}
	t := project.NewTask(ownerID, projectID, dto)
	if err := s.repo.CreateTask(ctx, t); err != nil {
		return nil, err
	}
	logProjectTask("created", ownerID, t)
	return t, nil
}

// UpdateTask частично правит задачу. Смена темы или проекта ставит задачу в
// конец новой темы; при переносе в другой проект тема сбрасывается в «Без
// темы», если в том же запросе не выбрана тема нового проекта.
func (s *ProjectService) UpdateTask(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TaskID, dto project.UpdateTaskDTO) (*project.Task, error) {
	dto.Normalize()
	if err := dto.Validate(); err != nil {
		return nil, err
	}
	t, err := s.repo.GetTask(ctx, ownerID, projectID, id)
	if err != nil {
		return nil, err
	}

	topicBefore := t.TopicID
	if dto.ProjectID != nil && *dto.ProjectID != projectID {
		if err := s.requireProject(ctx, ownerID, *dto.ProjectID); err != nil {
			if errors.Is(err, project.ErrNotFound) {
				return nil, validation.New("project_id", "Проект не найден")
			}
			return nil, err
		}
		t.ProjectID = *dto.ProjectID
		t.TopicID = nil
	}
	if dto.TopicID.Set {
		if err := s.requireTopic(ctx, ownerID, t.ProjectID, dto.TopicID.Value); err != nil {
			return nil, err
		}
		t.TopicID = dto.TopicID.Value
	}
	toEnd := t.ProjectID != projectID || !sameTopic(topicBefore, t.TopicID)

	if dto.Title != nil {
		t.Title = *dto.Title
	}
	if dto.Description != nil {
		t.Description = *dto.Description
	}
	if dto.Priority != nil {
		t.Priority = *dto.Priority
	}
	if dto.DueOn.Set {
		t.DueOn = dto.DueOn.Value
	}
	now := time.Now().UTC()
	if dto.Status != nil {
		t.SetStatus(*dto.Status, now)
	}
	t.UpdatedAt = now

	if err := s.repo.UpdateTask(ctx, t, projectID, toEnd); err != nil {
		return nil, err
	}
	logProjectTask("updated", ownerID, t)
	return t, nil
}

// MoveTask — перетаскивание: задача встает в тему dto.TopicID после
// dto.AfterID.
func (s *ProjectService) MoveTask(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TaskID, dto project.MoveTaskDTO) (*project.Task, error) {
	t, err := s.repo.GetTask(ctx, ownerID, projectID, id)
	if err != nil {
		return nil, err
	}
	if err := s.requireTopic(ctx, ownerID, projectID, dto.TopicID); err != nil {
		return nil, err
	}
	slots, err := s.repo.TaskSlots(ctx, ownerID, projectID, dto.TopicID)
	if err != nil {
		return nil, err
	}
	place, err := project.Place(slots, id, dto.AfterID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.MoveTask(ctx, ownerID, projectID, id, dto.TopicID, place); err != nil {
		return nil, err
	}
	t.TopicID = dto.TopicID
	t.Position = place.Position
	return t, nil
}

func (s *ProjectService) DeleteTask(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TaskID) error {
	err := s.repo.DeleteTask(ctx, ownerID, projectID, id)
	if err != nil && !errors.Is(err, project.ErrTaskNotFound) {
		return err
	}
	log.Printf("project task deleted owner_id=%s project_id=%s task_id=%s", ownerID, projectID, id)
	return nil
}

// requireProject проверяет, что проект есть и он свой: owner_id у темы и
// задачи ставит сервис, внешний ключ чужой проект не отсеет.
func (s *ProjectService) requireProject(ctx context.Context, ownerID string, id project.ProjectID) error {
	_, err := s.repo.Get(ctx, ownerID, id, "")
	return err
}

// requireTopic проверяет, что тема из этого проекта; nil — «Без темы».
func (s *ProjectService) requireTopic(ctx context.Context, ownerID string, projectID project.ProjectID, id *project.TopicID) error {
	if id == nil {
		return nil
	}
	_, err := s.repo.GetTopic(ctx, ownerID, projectID, *id)
	if errors.Is(err, project.ErrTopicNotFound) {
		return validation.New("topic_id", "Такой темы в проекте нет")
	}
	return err
}

func sameTopic(a, b *project.TopicID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// Названия и описания в лог не идут — это пользовательский контент.
func logProject(action, ownerID, id string) {
	log.Printf("project %s owner_id=%s project_id=%s", action, ownerID, id)
}

func logProjectTask(action, ownerID string, t *project.Task) {
	log.Printf("project task %s owner_id=%s project_id=%s task_id=%s status=%s",
		action, ownerID, t.ProjectID, t.ID, t.Status)
}
