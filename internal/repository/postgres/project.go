package postgres

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/project"
)

// projectCounts счетчики задач проекта p; $today — день пользователя для
// просроченных. Подзапросом, а не JOIN с GROUP BY: так один и тот же кусок
// годится и списку, и одному проекту.
const projectCounts = `
	(SELECT COUNT(*) FROM project_tasks t WHERE t.project_id = p.id),
	(SELECT COUNT(*) FROM project_tasks t WHERE t.project_id = p.id AND t.status = 'done'),
	(SELECT COUNT(*) FROM project_tasks t WHERE t.project_id = p.id AND t.status <> 'done' AND t.due_on < ?)`

const topicColumns = `id, project_id, owner_id, name, position, created_at, updated_at`

const projectTaskColumns = `id, project_id, owner_id, topic_id, title, description, status, priority,
	due_on, position, completed_at, created_at, updated_at`

// projectTaskOrder порядок задач в списке: «Без темы» последней группой,
// внутри темы — по позиции.
const projectTaskOrder = `ORDER BY topic_id NULLS LAST, position, created_at, id`

type ProjectRepo struct {
	pool *pgxpool.Pool
}

func NewProjectRepo(pool *pgxpool.Pool) *ProjectRepo {
	return &ProjectRepo{pool: pool}
}

func (r *ProjectRepo) List(ctx context.Context, ownerID string, filter project.ListFilter) ([]*project.Summary, error) {
	args := []any{filter.Today, ownerID}
	where := `WHERE p.owner_id = ?`
	if len(filter.Statuses) > 0 {
		statuses := make([]string, len(filter.Statuses))
		for i, s := range filter.Statuses {
			statuses[i] = string(s)
		}
		where += ` AND p.status = ANY(?)`
		args = append(args, statuses)
	} else {
		where += ` AND p.status <> 'archived'`
	}

	rows, err := r.pool.Query(ctx, rebind(
		`SELECT p.id, p.name, left(p.description, `+strconv.Itoa(project.SummaryLength)+`), p.status, p.color,
			p.created_at, p.updated_at,`+projectCounts+`
		 FROM projects p `+where+` ORDER BY p.created_at DESC, p.id`), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*project.Summary{}
	for rows.Next() {
		s := &project.Summary{}
		if err := rows.Scan(&s.ID, &s.Name, &s.Summary, &s.Status, &s.Color, &s.CreatedAt, &s.UpdatedAt,
			&s.Tasks.Total, &s.Tasks.Done, &s.Tasks.Overdue); err != nil {
			return nil, err
		}
		s.CreatedAt, s.UpdatedAt = s.CreatedAt.UTC(), s.UpdatedAt.UTC()
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) Get(ctx context.Context, ownerID string, id project.ProjectID, today string) (*project.Project, error) {
	p := &project.Project{}
	err := r.pool.QueryRow(ctx, rebind(
		`SELECT p.id, p.owner_id, p.name, p.description, p.status, p.color, p.created_at, p.updated_at,`+projectCounts+`
		 FROM projects p WHERE p.id = ? AND p.owner_id = ?`), today, id, ownerID,
	).Scan(&p.ID, &p.OwnerID, &p.Name, &p.Description, &p.Status, &p.Color, &p.CreatedAt, &p.UpdatedAt,
		&p.Tasks.Total, &p.Tasks.Done, &p.Tasks.Overdue)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, project.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.CreatedAt, p.UpdatedAt = p.CreatedAt.UTC(), p.UpdatedAt.UTC()
	return p, nil
}

func (r *ProjectRepo) Create(ctx context.Context, p *project.Project) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO projects (id, owner_id, name, description, status, color, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		p.ID, p.OwnerID, p.Name, p.Description, p.Status, p.Color, p.CreatedAt, p.UpdatedAt)
	return uniqueAs(err, project.ErrNameTaken)
}

func (r *ProjectRepo) Update(ctx context.Context, p *project.Project) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE projects SET name = $1, description = $2, status = $3, color = $4, updated_at = $5
		 WHERE id = $6 AND owner_id = $7`,
		p.Name, p.Description, p.Status, p.Color, p.UpdatedAt, p.ID, p.OwnerID)
	if err != nil {
		return uniqueAs(err, project.ErrNameTaken)
	}
	if !affectedOne(tag) {
		return project.ErrNotFound
	}
	return nil
}

// Delete — темы и задачи уходят каскадом по project_id.
func (r *ProjectRepo) Delete(ctx context.Context, ownerID string, id project.ProjectID) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1 AND owner_id = $2`, id, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return project.ErrNotFound
	}
	return nil
}

func (r *ProjectRepo) ListTopics(ctx context.Context, ownerID string, projectID project.ProjectID) ([]*project.Topic, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+topicColumns+` FROM project_topics WHERE project_id = $1 AND owner_id = $2
		 ORDER BY position, created_at, id`, projectID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*project.Topic{}
	for rows.Next() {
		t, err := scanTopic(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) GetTopic(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TopicID) (*project.Topic, error) {
	t, err := scanTopic(r.pool.QueryRow(ctx,
		`SELECT `+topicColumns+` FROM project_topics WHERE id = $1 AND project_id = $2 AND owner_id = $3`,
		id, projectID, ownerID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, project.ErrTopicNotFound
	}
	return t, err
}

// CreateTopic считает позицию в конце списка тем же запросом, что вставляет.
func (r *ProjectRepo) CreateTopic(ctx context.Context, t *project.Topic) error {
	err := r.pool.QueryRow(ctx,
		`INSERT INTO project_topics (id, project_id, owner_id, name, position, created_at, updated_at)
		 SELECT $1, $2, $3, $4, COALESCE(MAX(position), 0) + $5, $6, $7
		 FROM project_topics WHERE project_id = $2
		 RETURNING position`,
		t.ID, t.ProjectID, t.OwnerID, t.Name, project.PositionStep, t.CreatedAt, t.UpdatedAt,
	).Scan(&t.Position)
	return uniqueAs(err, project.ErrTopicNameTaken)
}

func (r *ProjectRepo) UpdateTopic(ctx context.Context, t *project.Topic) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE project_topics SET name = $1, updated_at = $2 WHERE id = $3 AND project_id = $4 AND owner_id = $5`,
		t.Name, t.UpdatedAt, t.ID, t.ProjectID, t.OwnerID)
	if err != nil {
		return uniqueAs(err, project.ErrTopicNameTaken)
	}
	if !affectedOne(tag) {
		return project.ErrTopicNotFound
	}
	return nil
}

func (r *ProjectRepo) MoveTopic(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TopicID, place project.Placement[project.TopicID]) error {
	return r.place(ctx, "project_topics", ownerID, projectID, string(id), nil, false, place.Position, slotIDs(place.Renumber), slotPositions(place.Renumber), project.ErrTopicNotFound)
}

func (r *ProjectRepo) DeleteTopic(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TopicID, withTasks bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// без withTasks задачи уходят в «Без темы» внешним ключом ON DELETE SET
	// NULL; в конец группы, чтобы не перемешаться с теми, что там уже есть
	if withTasks {
		if _, err := tx.Exec(ctx,
			`DELETE FROM project_tasks WHERE topic_id = $1 AND project_id = $2 AND owner_id = $3`,
			id, projectID, ownerID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx,
			`UPDATE project_tasks SET topic_id = NULL,
				position = (SELECT COALESCE(MAX(position), 0) FROM project_tasks
				            WHERE project_id = $2 AND topic_id IS NULL) + position
			 WHERE topic_id = $1 AND project_id = $2 AND owner_id = $3`,
			id, projectID, ownerID); err != nil {
			return err
		}
	}

	tag, err := tx.Exec(ctx,
		`DELETE FROM project_topics WHERE id = $1 AND project_id = $2 AND owner_id = $3`, id, projectID, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return project.ErrTopicNotFound
	}
	return tx.Commit(ctx)
}

func (r *ProjectRepo) ListTasks(ctx context.Context, ownerID string, projectID project.ProjectID, filter project.TaskFilter) ([]*project.TaskItem, error) {
	where := `WHERE project_id = ? AND owner_id = ?`
	args := []any{projectID, ownerID}
	if filter.Status != nil {
		where += ` AND status = ?`
		args = append(args, *filter.Status)
	}
	if filter.TopicID.Set {
		if filter.TopicID.Value == nil {
			where += ` AND topic_id IS NULL`
		} else {
			where += ` AND topic_id = ?`
			args = append(args, string(*filter.TopicID.Value))
		}
	}

	rows, err := r.pool.Query(ctx, rebind(
		`SELECT id, topic_id, title, description <> '', status, priority, due_on, position,
			completed_at, created_at, updated_at
		 FROM project_tasks `+where+` `+projectTaskOrder), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []*project.TaskItem{}
	for rows.Next() {
		t := &project.TaskItem{}
		var topicID *string
		if err := rows.Scan(&t.ID, &topicID, &t.Title, &t.HasDescription, &t.Status, &t.Priority, &t.DueOn,
			&t.Position, &t.CompletedAt, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.TopicID = topicFromDB(topicID)
		t.CompletedAt = utcPtr(t.CompletedAt)
		t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) TaskSlots(ctx context.Context, ownerID string, projectID project.ProjectID, topicID *project.TopicID) ([]project.Slot[project.TaskID], error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, position FROM project_tasks
		 WHERE project_id = $1 AND owner_id = $2 AND topic_id IS NOT DISTINCT FROM $3
		 ORDER BY position, created_at, id`,
		projectID, ownerID, topicToDB(topicID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []project.Slot[project.TaskID]
	for rows.Next() {
		var s project.Slot[project.TaskID]
		if err := rows.Scan(&s.ID, &s.Position); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *ProjectRepo) GetTask(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TaskID) (*project.Task, error) {
	t := &project.Task{}
	var topicID *string
	err := r.pool.QueryRow(ctx,
		`SELECT `+projectTaskColumns+` FROM project_tasks WHERE id = $1 AND project_id = $2 AND owner_id = $3`,
		id, projectID, ownerID,
	).Scan(&t.ID, &t.ProjectID, &t.OwnerID, &topicID, &t.Title, &t.Description, &t.Status, &t.Priority,
		&t.DueOn, &t.Position, &t.CompletedAt, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, project.ErrTaskNotFound
	}
	if err != nil {
		return nil, err
	}
	t.TopicID = topicFromDB(topicID)
	t.CompletedAt = utcPtr(t.CompletedAt)
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	return t, nil
}

func (r *ProjectRepo) CreateTask(ctx context.Context, t *project.Task) error {
	return r.pool.QueryRow(ctx,
		`INSERT INTO project_tasks (`+projectTaskColumns+`)
		 SELECT $1, $2, $3, $4::text, $5, $6, $7, $8, $9, COALESCE(MAX(position), 0) + $10, $11, $12, $13
		 FROM project_tasks WHERE project_id = $2 AND topic_id IS NOT DISTINCT FROM $4::text
		 RETURNING position`,
		t.ID, t.ProjectID, t.OwnerID, topicToDB(t.TopicID), t.Title, t.Description, t.Status, t.Priority,
		t.DueOn, project.PositionStep, t.CompletedAt, t.CreatedAt, t.UpdatedAt,
	).Scan(&t.Position)
}

func (r *ProjectRepo) UpdateTask(ctx context.Context, t *project.Task, fromProject project.ProjectID, toEnd bool) error {
	// позиция в конце новой темы считается без самой задачи
	err := r.pool.QueryRow(ctx,
		`UPDATE project_tasks SET project_id = $1, topic_id = $2::text, title = $3, description = $4,
			status = $5, priority = $6, due_on = $7, completed_at = $8, updated_at = $9,
			position = CASE WHEN $10::boolean THEN (
				SELECT COALESCE(MAX(position), 0) + $11 FROM project_tasks
				WHERE project_id = $1 AND topic_id IS NOT DISTINCT FROM $2::text AND id <> $12
			) ELSE position END
		 WHERE id = $12 AND project_id = $13 AND owner_id = $14
		 RETURNING position`,
		t.ProjectID, topicToDB(t.TopicID), t.Title, t.Description, t.Status, t.Priority, t.DueOn,
		t.CompletedAt, t.UpdatedAt, toEnd, project.PositionStep, t.ID, fromProject, t.OwnerID,
	).Scan(&t.Position)
	if errors.Is(err, pgx.ErrNoRows) {
		return project.ErrTaskNotFound
	}
	return err
}

func (r *ProjectRepo) MoveTask(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TaskID, topicID *project.TopicID, place project.Placement[project.TaskID]) error {
	return r.place(ctx, "project_tasks", ownerID, projectID, string(id), topicToDB(topicID), true, place.Position, slotIDs(place.Renumber), slotPositions(place.Renumber), project.ErrTaskNotFound)
}

func (r *ProjectRepo) DeleteTask(ctx context.Context, ownerID string, projectID project.ProjectID, id project.TaskID) error {
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM project_tasks WHERE id = $1 AND project_id = $2 AND owner_id = $3`, id, projectID, ownerID)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return project.ErrTaskNotFound
	}
	return nil
}

// place ставит тему или задачу на новую позицию, а при перенумерации
// переписывает позиции всего списка — одной транзакцией, чтобы список не
// оказался наполовину перенумерован. У задачи вместе с позицией меняется
// тема (withTopic).
func (r *ProjectRepo) place(ctx context.Context, table, ownerID string, projectID project.ProjectID, id string, topicID any, withTopic bool, position int, renumberIDs []string, renumberPositions []int, notFound error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	set := `position = $1`
	args := []any{position, id, projectID, ownerID}
	if withTopic {
		set += `, topic_id = $5::text`
		args = append(args, topicID)
	}
	tag, err := tx.Exec(ctx,
		`UPDATE `+table+` SET `+set+` WHERE id = $2 AND project_id = $3 AND owner_id = $4`, args...)
	if err != nil {
		return err
	}
	if !affectedOne(tag) {
		return notFound
	}

	if len(renumberIDs) > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE `+table+` x SET position = o.position
			 FROM unnest($1::text[], $2::int[]) AS o(id, position)
			 WHERE x.id = o.id AND x.project_id = $3 AND x.owner_id = $4`,
			renumberIDs, renumberPositions, projectID, ownerID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTopic(row rowScanner) (*project.Topic, error) {
	t := &project.Topic{}
	if err := row.Scan(&t.ID, &t.ProjectID, &t.OwnerID, &t.Name, &t.Position, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	return t, nil
}

func slotIDs[ID ~string](slots []project.Slot[ID]) []string {
	out := make([]string, len(slots))
	for i, s := range slots {
		out[i] = string(s.ID)
	}
	return out
}

func slotPositions[ID comparable](slots []project.Slot[ID]) []int {
	out := make([]int, len(slots))
	for i, s := range slots {
		out[i] = s.Position
	}
	return out
}

func topicToDB(id *project.TopicID) any {
	if id == nil {
		return nil
	}
	return string(*id)
}

func topicFromDB(id *string) *project.TopicID {
	if id == nil {
		return nil
	}
	t := project.TopicID(*id)
	return &t
}

// uniqueAs переводит нарушение уникального индекса в доменную ошибку: у
// каждой из таблиц он один — название.
func uniqueAs(err, domainErr error) error {
	if isUniqueViolation(err) {
		return domainErr
	}
	return err
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
