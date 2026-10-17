package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"nexus/internal/domain/push"
)

type PushRepo struct {
	pool *pgxpool.Pool
}

func NewPushRepo(pool *pgxpool.Pool) *PushRepo {
	return &PushRepo{pool: pool}
}

// Save — upsert по endpoint. Владелец перезаписывается: браузер, где вышли
// из одного аккаунта и вошли в другой, должен получать уведомления только
// нового.
func (r *PushRepo) Save(ctx context.Context, s *push.Subscription) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO push_subscriptions (endpoint, owner_id, p256dh, auth, created_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (endpoint) DO UPDATE
		   SET owner_id = EXCLUDED.owner_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth`,
		s.Endpoint, s.OwnerID, s.P256dh, s.Auth, s.CreatedAt,
	)
	return err
}

func (r *PushRepo) Delete(ctx context.Context, ownerID, endpoint string) error {
	_, err := r.pool.Exec(ctx,
		`DELETE FROM push_subscriptions WHERE endpoint = $1 AND owner_id = $2`, endpoint, ownerID,
	)
	return err
}

func (r *PushRepo) DeleteGone(ctx context.Context, endpoint string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
	return err
}

func (r *PushRepo) ListByOwner(ctx context.Context, ownerID string) ([]*push.Subscription, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT endpoint, owner_id, p256dh, auth, created_at
		   FROM push_subscriptions WHERE owner_id = $1 ORDER BY created_at`,
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*push.Subscription
	for rows.Next() {
		s := &push.Subscription{}
		if err := rows.Scan(&s.Endpoint, &s.OwnerID, &s.P256dh, &s.Auth, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
