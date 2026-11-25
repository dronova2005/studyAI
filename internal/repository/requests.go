package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type RequestRepository struct{ pool *pgxpool.Pool }

func NewRequestRepository(pool *pgxpool.Pool) *RequestRepository {
	return &RequestRepository{pool: pool}
}

func (r *RequestRepository) Create(ctx context.Context, userID int64, status string, attempts int) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO generation_requests (user_id, status, attempts) VALUES ($1,$2,$3)`,
		userID, status, attempts)
	return mapErr(err)
}

func (r *RequestRepository) CountSince(ctx context.Context, userID int64, since time.Time) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM generation_requests WHERE user_id = $1 AND created_at > $2`,
		userID, since).Scan(&n)
	if err != nil {
		return 0, mapErr(err)
	}
	return n, nil
}

func (r *RequestRepository) OldestSince(ctx context.Context, userID int64, since time.Time) (time.Time, bool, error) {
	var ts *time.Time
	err := r.pool.QueryRow(ctx,
		`SELECT min(created_at) FROM generation_requests WHERE user_id = $1 AND created_at > $2`,
		userID, since).Scan(&ts)
	if err != nil {
		return time.Time{}, false, mapErr(err)
	}
	if ts == nil {
		return time.Time{}, false, nil
	}
	return *ts, true, nil
}
