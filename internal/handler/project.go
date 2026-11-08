package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"nexus/internal/domain/project"
	ownermw "nexus/internal/middleware"
	"nexus/pkg/httputil"
	"nexus/pkg/validation"
)

type ProjectHandler struct {
	svc project.Service
}

func NewProjectHandler(svc project.Service) *ProjectHandler {
	return &ProjectHandler{svc: svc}
}

// projectBody тело проекта. Указатели различают «не передано» и «пусто»;
// статус и цвет проверяет валидатор DTO по тегу oneof.
type projectBody struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
	Color       *string `json:"color"`
}

// projectTaskBody тело задачи проекта. topic_id и due_on — Nullable: null у
// них осмыслен («Без темы», «без срока») и отличается от «не передано».
type projectTaskBody struct {
	Title       *string                           `json:"title"`
	Description *string                           `json:"description"`
	Status      *string                           `json:"status"`
	Priority    *string                           `json:"priority"`
	TopicID     project.Nullable[project.TopicID] `json:"topic_id"`
	DueOn       project.Nullable[string]          `json:"due_on"`
	ProjectID   *string                           `json:"project_id"`
}

func (h *ProjectHandler) List(w http.ResponseWriter, r *http.Request) {
	statuses, err := project.ParseStatuses(r.URL.Query().Get("status"))
	if err != nil {
		projectError(w, err)
		return
	}
	today, err := todayParam(r)
	if err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	list, err := h.svc.List(r.Context(), ownerID, project.ListFilter{Statuses: statuses, Today: today})
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, list)
}

func (h *ProjectHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body projectBody
	if err := decodeJSON(w, r, &body); err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.Create(r.Context(), ownerID, project.CreateProjectDTO{
		Name:        deref(body.Name),
		Description: deref(body.Description),
		Status:      (*project.Status)(body.Status),
		Color:       (*project.Color)(body.Color),
	})
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, p)
}

func (h *ProjectHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return
	}
	today, err := todayParam(r)
	if err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.Get(r.Context(), ownerID, id, today)
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

func (h *ProjectHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return
	}
	today, err := todayParam(r)
	if err != nil {
		projectError(w, err)
		return
	}
	var body projectBody
	if err := decodeJSON(w, r, &body); err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	p, err := h.svc.Update(r.Context(), ownerID, id, project.UpdateProjectDTO{
		Name:        body.Name,
		Description: body.Description,
		Status:      (*project.Status)(body.Status),
		Color:       (*project.Color)(body.Color),
	}, today)
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, p)
}

func (h *ProjectHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.Delete(r.Context(), ownerID, id); err != nil {
		projectError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ProjectHandler) ListTopics(w http.ResponseWriter, r *http.Request) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	topics, err := h.svc.ListTopics(r.Context(), ownerID, id)
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, topics)
}

func (h *ProjectHandler) CreateTopic(w http.ResponseWriter, r *http.Request) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.CreateTopic(r.Context(), ownerID, id, project.CreateTopicDTO{Name: body.Name})
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, t)
}

func (h *ProjectHandler) UpdateTopic(w http.ResponseWriter, r *http.Request) {
	id, topicID, ok := topicIDParams(w, r)
	if !ok {
		return
	}
	var body struct {
		Name *string `json:"name"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.UpdateTopic(r.Context(), ownerID, id, topicID, project.UpdateTopicDTO{Name: body.Name})
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

// MoveTopic: after_id обязателен явно, null — в начало. Отсутствие поля не
// трактуется как «куда-нибудь»: место темы целиком задает тело.
func (h *ProjectHandler) MoveTopic(w http.ResponseWriter, r *http.Request) {
	id, topicID, ok := topicIDParams(w, r)
	if !ok {
		return
	}
	var body struct {
		AfterID project.Nullable[project.TopicID] `json:"after_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		projectError(w, err)
		return
	}
	afterID, err := requiredNullableID(body.AfterID, "after_id", "Укажите тему, после которой встать, или null для начала")
	if err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.MoveTopic(r.Context(), ownerID, id, topicID, project.MoveTopicDTO{AfterID: afterID})
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

func (h *ProjectHandler) DeleteTopic(w http.ResponseWriter, r *http.Request) {
	id, topicID, ok := topicIDParams(w, r)
	if !ok {
		return
	}
	withTasks := r.URL.Query().Get("with_tasks") == "true"
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeleteTopic(r.Context(), ownerID, id, topicID, withTasks); err != nil {
		projectError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListTasks: topic_id=none — задачи «Без темы».
func (h *ProjectHandler) ListTasks(w http.ResponseWriter, r *http.Request) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return
	}
	var filter project.TaskFilter
	q := r.URL.Query()
	if raw := q.Get("status"); raw != "" {
		status, err := project.ParseTaskStatus(raw)
		if err != nil {
			projectError(w, err)
			return
		}
		filter.Status = &status
	}
	switch raw := q.Get("topic_id"); raw {
	case "":
	case "none":
		filter.TopicID = project.Nullable[project.TopicID]{Set: true}
	default:
		if err := validation.Var(raw, "topic_id", "uuid"); err != nil {
			projectError(w, err)
			return
		}
		topicID := project.TopicID(raw)
		filter.TopicID = project.Nullable[project.TopicID]{Set: true, Value: &topicID}
	}

	ownerID, _ := ownermw.OwnerID(r.Context())
	tasks, err := h.svc.ListTasks(r.Context(), ownerID, id, filter)
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, tasks)
}

func (h *ProjectHandler) GetTask(w http.ResponseWriter, r *http.Request) {
	id, taskID, ok := projectTaskIDParams(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.GetTask(r.Context(), ownerID, id, taskID)
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

func (h *ProjectHandler) CreateTask(w http.ResponseWriter, r *http.Request) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return
	}
	var body projectTaskBody
	if err := decodeJSON(w, r, &body); err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.CreateTask(r.Context(), ownerID, id, project.CreateTaskDTO{
		Title:       deref(body.Title),
		Description: deref(body.Description),
		TopicID:     body.TopicID.Value,
		Status:      (*project.TaskStatus)(body.Status),
		Priority:    (*project.Priority)(body.Priority),
		DueOn:       body.DueOn.Value,
	})
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusCreated, t)
}

func (h *ProjectHandler) UpdateTask(w http.ResponseWriter, r *http.Request) {
	id, taskID, ok := projectTaskIDParams(w, r)
	if !ok {
		return
	}
	var body projectTaskBody
	if err := decodeJSON(w, r, &body); err != nil {
		projectError(w, err)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.UpdateTask(r.Context(), ownerID, id, taskID, project.UpdateTaskDTO{
		Title:       body.Title,
		Description: body.Description,
		Status:      (*project.TaskStatus)(body.Status),
		Priority:    (*project.Priority)(body.Priority),
		ProjectID:   (*project.ProjectID)(body.ProjectID),
		TopicID:     body.TopicID,
		DueOn:       body.DueOn,
	})
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

// MoveTask: topic_id и after_id обязательны явно; null — «Без темы» и
// «в начало темы» соответственно.
func (h *ProjectHandler) MoveTask(w http.ResponseWriter, r *http.Request) {
	id, taskID, ok := projectTaskIDParams(w, r)
	if !ok {
		return
	}
	var body struct {
		TopicID project.Nullable[project.TopicID] `json:"topic_id"`
		AfterID project.Nullable[project.TaskID]  `json:"after_id"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		projectError(w, err)
		return
	}
	var errs validation.Errors
	topicID, err := requiredNullableID(body.TopicID, "topic_id", "Укажите тему или null для «Без темы»")
	if err != nil {
		errs = append(errs, err.(validation.Errors)...)
	}
	afterID, err := requiredNullableID(body.AfterID, "after_id", "Укажите задачу, после которой встать, или null для начала")
	if err != nil {
		errs = append(errs, err.(validation.Errors)...)
	}
	if len(errs) > 0 {
		projectError(w, errs)
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	t, err := h.svc.MoveTask(r.Context(), ownerID, id, taskID, project.MoveTaskDTO{TopicID: topicID, AfterID: afterID})
	if err != nil {
		projectError(w, err)
		return
	}
	httputil.WriteData(w, http.StatusOK, t)
}

func (h *ProjectHandler) DeleteTask(w http.ResponseWriter, r *http.Request) {
	id, taskID, ok := projectTaskIDParams(w, r)
	if !ok {
		return
	}
	ownerID, _ := ownermw.OwnerID(r.Context())
	if err := h.svc.DeleteTask(r.Context(), ownerID, id, taskID); err != nil {
		projectError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// requiredNullableID: поле обязано быть в теле; null допустим, значение —
// только UUID. Ошибки — всегда validation.Errors.
func requiredNullableID[ID ~string](n project.Nullable[ID], field, missing string) (*ID, error) {
	if !n.Set {
		return nil, validation.New(field, missing)
	}
	if n.Value == nil {
		return nil, nil
	}
	if err := validation.Var(string(*n.Value), field, "uuid"); err != nil {
		return nil, err
	}
	return n.Value, nil
}

// todayParam — «сегодня» пользователя для просроченных задач. Клиент шлет
// свой день: в полночь по Москве на сервере в UTC еще вчера. Без параметра —
// день сервера.
func todayParam(r *http.Request) (string, error) {
	raw := r.URL.Query().Get("today")
	if raw == "" {
		return time.Now().UTC().Format(time.DateOnly), nil
	}
	return project.ParseDay("today", raw)
}

func projectIDParam(w http.ResponseWriter, r *http.Request) (project.ProjectID, bool) {
	id := chi.URLParam(r, "id")
	if err := requireUUID(id); err != nil {
		projectError(w, err)
		return "", false
	}
	return project.ProjectID(id), true
}

func topicIDParams(w http.ResponseWriter, r *http.Request) (project.ProjectID, project.TopicID, bool) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return "", "", false
	}
	topicID := chi.URLParam(r, "topicId")
	if err := validation.Var(topicID, "topic_id", "uuid"); err != nil {
		projectError(w, err)
		return "", "", false
	}
	return id, project.TopicID(topicID), true
}

func projectTaskIDParams(w http.ResponseWriter, r *http.Request) (project.ProjectID, project.TaskID, bool) {
	id, ok := projectIDParam(w, r)
	if !ok {
		return "", "", false
	}
	taskID := chi.URLParam(r, "taskId")
	if err := validation.Var(taskID, "task_id", "uuid"); err != nil {
		projectError(w, err)
		return "", "", false
	}
	return id, project.TaskID(taskID), true
}

func projectError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, project.ErrNotFound):
		writeNotFound(w, "Проект не найден")
	case errors.Is(err, project.ErrTopicNotFound):
		writeNotFound(w, "Тема не найдена")
	case errors.Is(err, project.ErrTaskNotFound):
		writeNotFound(w, "Задача не найдена")
	case errors.Is(err, project.ErrNameTaken):
		httputil.WriteValidationError(w, http.StatusConflict, httputil.CodeConflict,
			"Проект с таким названием уже есть",
			[]httputil.Violation{{Field: "name", Message: "Проект с таким названием уже есть"}})
	case errors.Is(err, project.ErrTopicNameTaken):
		httputil.WriteValidationError(w, http.StatusConflict, httputil.CodeConflict,
			"Тема с таким названием в проекте уже есть",
			[]httputil.Violation{{Field: "name", Message: "Тема с таким названием в проекте уже есть"}})
	default:
		writeCommonError(w, err)
	}
}
