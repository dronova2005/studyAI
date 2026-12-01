package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// RequestRepository – операции с таблицей generation_requests (учёт лимита
// генераций, FR-14, FR-15).
type RequestRepository struct {
	pool *pgxpool.Pool
}

// NewRequestRepository создаёт репозиторий обращений к модели.
func NewRequestRepository(pool *pgxpool.Pool) *RequestRepository {
	return &RequestRepository{pool: pool}
}

// createRequestSQL записывает факт обращения к модели. Одна запись хранит
// число попыток, поэтому повторы по FR-08 не уменьшают лимит пользователя.
const createRequestSQL = `
INSERT INTO generation_requests (user_id, status, attempts)
VALUES ($1, $2, $3)`

// Create записывает обращение к модели.
func (r *RequestRepository) Create(ctx context.Context, userID int64, status string, attempts int) error {
	if _, err := r.pool.Exec(ctx, createRequestSQL, userID, status, attempts); err != nil {
		return mapErr(err)
	}
	return nil
}

// countSinceSQL считает обращения пользователя в скользящем окне.
const countSinceSQL = `
SELECT count(*)
FROM generation_requests
WHERE user_id = $1 AND created_at > $2`

// CountSince возвращает число обращений пользователя после момента since.
func (r *RequestRepository) CountSince(ctx context.Context, userID int64, since time.Time) (int, error) {
	var count int
	if err := r.pool.QueryRow(ctx, countSinceSQL, userID, since).Scan(&count); err != nil {
		return 0, mapErr(err)
	}
	return count, nil
}

// oldestSinceSQL возвращает время самого старого обращения в окне: по нему
// рассчитывается, через сколько минут освободится лимит.
const oldestSinceSQL = `
SELECT min(created_at)
FROM generation_requests
WHERE user_id = $1 AND created_at > $2`

// OldestSince возвращает время самого старого обращения после since.
// Нулевое время означает, что обращений нет.
func (r *RequestRepository) OldestSince(ctx context.Context, userID int64, since time.Time) (time.Time, error) {
	// min() возвращает NULL, если строк нет, поэтому используется NullTime.
	var oldest sql.NullTime
	if err := r.pool.QueryRow(ctx, oldestSinceSQL, userID, since).Scan(&oldest); err != nil {
		return time.Time{}, mapErr(err)
	}
	if !oldest.Valid {
		return time.Time{}, nil
	}
	return oldest.Time, nil
}
