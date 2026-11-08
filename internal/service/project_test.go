package service

import (
	"context"
	"errors"
	"testing"

	"nexus/internal/domain/project"
	"nexus/pkg/validation"
)

// fakeProjectRepo хранит проекты, темы и задачи в памяти — ровно то, что
// трогают проверяемые правила; остальные методы паникуют через nil-интерфейс.
type fakeProjectRepo struct {
	project.Repository
	projects map[project.ProjectID]string // id → owner
	topics   map[project.TopicID]project.ProjectID
	tasks    map[project.TaskID]*project.Task

	updatedToEnd bool
	movedPlace   project.Placement[project.TaskID]
}

func newFakeProjectRepo() *fakeProjectRepo {
	return &fakeProjectRepo{
		projects: map[project.ProjectID]string{},
		topics:   map[project.TopicID]project.ProjectID{},
		tasks:    map[project.TaskID]*project.Task{},
	}
}

func (r *fakeProjectRepo) Get(_ context.Context, owner string, id project.ProjectID, _ string) (*project.Project, error) {
	if r.projects[id] != owner {
		return nil, project.ErrNotFound
	}
	return &project.Project{ID: id, OwnerID: owner}, nil
}

func (r *fakeProjectRepo) GetTopic(_ context.Context, _ string, projectID project.ProjectID, id project.TopicID) (*project.Topic, error) {
	if p, ok := r.topics[id]; !ok || p != projectID {
		return nil, project.ErrTopicNotFound
	}
	return &project.Topic{ID: id, ProjectID: projectID}, nil
}

func (r *fakeProjectRepo) CreateTask(_ context.Context, t *project.Task) error {
	r.tasks[t.ID] = t
	return nil
}

func (r *fakeProjectRepo) GetTask(_ context.Context, owner string, projectID project.ProjectID, id project.TaskID) (*project.Task, error) {
	t, ok := r.tasks[id]
	if !ok || t.OwnerID != owner || t.ProjectID != projectID {
		return nil, project.ErrTaskNotFound
	}
	copy := *t
	return &copy, nil
}

func (r *fakeProjectRepo) UpdateTask(_ context.Context, t *project.Task, _ project.ProjectID, toEnd bool) error {
	r.updatedToEnd = toEnd
	r.tasks[t.ID] = t
	return nil
}

func (r *fakeProjectRepo) TaskSlots(_ context.Context, _ string, _ project.ProjectID, _ *project.TopicID) ([]project.Slot[project.TaskID], error) {
	return []project.Slot[project.TaskID]{{ID: "a", Position: 1024}, {ID: "b", Position: 2048}}, nil
}

func (r *fakeProjectRepo) MoveTask(_ context.Context, _ string, _ project.ProjectID, _ project.TaskID, _ *project.TopicID, place project.Placement[project.TaskID]) error {
	r.movedPlace = place
	return nil
}

const (
	owner    = "owner-1"
	projectA = project.ProjectID("11111111-1111-1111-1111-111111111111")
	projectB = project.ProjectID("22222222-2222-2222-2222-222222222222")
	topicA   = project.TopicID("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	topicB   = project.TopicID("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
)

func setupProjects() (*ProjectService, *fakeProjectRepo) {
	repo := newFakeProjectRepo()
	repo.projects[projectA] = owner
	repo.projects[projectB] = owner
	repo.topics[topicA] = projectA
	repo.topics[topicB] = projectB
	return NewProjectService(repo), repo
}

func topicPtr(id project.TopicID) *project.TopicID { return &id }

func wantFieldError(t *testing.T, err error, field string) {
	t.Helper()
	var invalid validation.Errors
	if !errors.As(err, &invalid) {
		t.Fatalf("want validation error on %s, got %v", field, err)
	}
	for _, fe := range invalid {
		if fe.Path == field {
			return
		}
	}
	t.Fatalf("want validation error on %s, got %v", field, invalid)
}

func TestCreateTaskRejectsTopicOfOtherProject(t *testing.T) {
	svc, _ := setupProjects()
	_, err := svc.CreateTask(context.Background(), owner, projectA, project.CreateTaskDTO{Title: "x", TopicID: topicPtr(topicB)})
	wantFieldError(t, err, "topic_id")

	task, err := svc.CreateTask(context.Background(), owner, projectA, project.CreateTaskDTO{Title: "x", TopicID: topicPtr(topicA)})
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != project.TaskTodo || task.Priority != project.PriorityNormal {
		t.Fatalf("defaults: status=%s priority=%s", task.Status, task.Priority)
	}
}

func TestCreateTaskInForeignProject(t *testing.T) {
	svc, _ := setupProjects()
	_, err := svc.CreateTask(context.Background(), "someone-else", projectA, project.CreateTaskDTO{Title: "x"})
	if !errors.Is(err, project.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestUpdateTaskTransferResetsTopic(t *testing.T) {
	svc, repo := setupProjects()
	ctx := context.Background()
	task, err := svc.CreateTask(ctx, owner, projectA, project.CreateTaskDTO{Title: "x", TopicID: topicPtr(topicA)})
	if err != nil {
		t.Fatal(err)
	}

	target := projectB
	moved, err := svc.UpdateTask(ctx, owner, projectA, task.ID, project.UpdateTaskDTO{ProjectID: &target})
	if err != nil {
		t.Fatal(err)
	}
	if moved.ProjectID != projectB || moved.TopicID != nil {
		t.Fatalf("transfer: project=%s topic=%v, want %s and no topic", moved.ProjectID, moved.TopicID, projectB)
	}
	if !repo.updatedToEnd {
		t.Fatal("transferred task must go to the end of the group")
	}
}

func TestUpdateTaskTransferWithTopicOfTarget(t *testing.T) {
	svc, _ := setupProjects()
	ctx := context.Background()
	task, _ := svc.CreateTask(ctx, owner, projectA, project.CreateTaskDTO{Title: "x"})

	target := projectB
	// тема старого проекта в новом недопустима
	_, err := svc.UpdateTask(ctx, owner, projectA, task.ID, project.UpdateTaskDTO{
		ProjectID: &target, TopicID: project.Nullable[project.TopicID]{Set: true, Value: topicPtr(topicA)},
	})
	wantFieldError(t, err, "topic_id")

	moved, err := svc.UpdateTask(ctx, owner, projectA, task.ID, project.UpdateTaskDTO{
		ProjectID: &target, TopicID: project.Nullable[project.TopicID]{Set: true, Value: topicPtr(topicB)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if moved.TopicID == nil || *moved.TopicID != topicB {
		t.Fatalf("topic = %v, want %s", moved.TopicID, topicB)
	}
}

func TestUpdateTaskTransferToUnknownProject(t *testing.T) {
	svc, _ := setupProjects()
	ctx := context.Background()
	task, _ := svc.CreateTask(ctx, owner, projectA, project.CreateTaskDTO{Title: "x"})

	unknown := project.ProjectID("33333333-3333-3333-3333-333333333333")
	_, err := svc.UpdateTask(ctx, owner, projectA, task.ID, project.UpdateTaskDTO{ProjectID: &unknown})
	wantFieldError(t, err, "project_id")
}

func TestUpdateTaskKeepsPlaceWithoutTopicChange(t *testing.T) {
	svc, repo := setupProjects()
	ctx := context.Background()
	task, _ := svc.CreateTask(ctx, owner, projectA, project.CreateTaskDTO{Title: "x", TopicID: topicPtr(topicA)})

	title := "y"
	if _, err := svc.UpdateTask(ctx, owner, projectA, task.ID, project.UpdateTaskDTO{
		Title: &title, TopicID: project.Nullable[project.TopicID]{Set: true, Value: topicPtr(topicA)},
	}); err != nil {
		t.Fatal(err)
	}
	if repo.updatedToEnd {
		t.Fatal("same topic must keep the position")
	}

	if _, err := svc.UpdateTask(ctx, owner, projectA, task.ID, project.UpdateTaskDTO{
		TopicID: project.Nullable[project.TopicID]{Set: true},
	}); err != nil {
		t.Fatal(err)
	}
	if !repo.updatedToEnd {
		t.Fatal("moving to «Без темы» must put the task at the end")
	}
}

func TestUpdateTaskCompletedAt(t *testing.T) {
	svc, _ := setupProjects()
	ctx := context.Background()
	task, _ := svc.CreateTask(ctx, owner, projectA, project.CreateTaskDTO{Title: "x"})

	done := project.TaskDone
	got, err := svc.UpdateTask(ctx, owner, projectA, task.ID, project.UpdateTaskDTO{Status: &done})
	if err != nil {
		t.Fatal(err)
	}
	if got.CompletedAt == nil {
		t.Fatal("done must set completed_at")
	}
	todo := project.TaskTodo
	got, _ = svc.UpdateTask(ctx, owner, projectA, task.ID, project.UpdateTaskDTO{Status: &todo})
	if got.CompletedAt != nil {
		t.Fatal("todo must clear completed_at")
	}
}

func TestMoveTask(t *testing.T) {
	svc, repo := setupProjects()
	ctx := context.Background()
	task, _ := svc.CreateTask(ctx, owner, projectA, project.CreateTaskDTO{Title: "x"})

	after := project.TaskID("a")
	moved, err := svc.MoveTask(ctx, owner, projectA, task.ID, project.MoveTaskDTO{TopicID: topicPtr(topicA), AfterID: &after})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Position != 1536 || repo.movedPlace.Position != 1536 {
		t.Fatalf("position = %d, want 1536", moved.Position)
	}
	if moved.TopicID == nil || *moved.TopicID != topicA {
		t.Fatalf("topic = %v, want %s", moved.TopicID, topicA)
	}

	_, err = svc.MoveTask(ctx, owner, projectA, task.ID, project.MoveTaskDTO{TopicID: topicPtr(topicB)})
	wantFieldError(t, err, "topic_id")
}
