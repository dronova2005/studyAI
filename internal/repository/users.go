package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"studyai/internal/domain"
)

// UserRepository – операции с таблицей users.
type UserRepository struct {
	pool *pgxpool.Pool
}

// NewUserRepository создаёт репозиторий пользователей.
func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

// createUserSQL добавляет пользователя. Значения передаются параметрами
// ($1, $2), а не склейкой строки: пользовательский ввод никогда не становится
// частью SQL (NFR-05).
const createUserSQL = `
INSERT INTO users (email, password_hash)
VALUES ($1, $2)
RETURNING id, email, password_hash, created_at`

// Create добавляет пользователя. Повторный адрес даёт domain.ErrDuplicate
// благодаря ограничению UNIQUE(email).
func (r *UserRepository) Create(ctx context.Context, email, passwordHash string) (domain.User, error) {
	var user domain.User
	err := r.pool.QueryRow(ctx, createUserSQL, email, passwordHash).
		Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	return user, nil
}

// getByEmailSQL находит пользователя по адресу. Адрес хранится в нижнем
// регистре, поэтому поиск точный.
const getByEmailSQL = `SELECT id, email, password_hash, created_at FROM users WHERE email = $1`

// GetByEmail находит пользователя по адресу.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	var user domain.User
	err := r.pool.QueryRow(ctx, getByEmailSQL, email).
		Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	return user, nil
}

// getByIDSQL находит пользователя по идентификатору.
const getByIDSQL = `SELECT id, email, password_hash, created_at FROM users WHERE id = $1`

// GetByID находит пользователя по идентификатору.
func (r *UserRepository) GetByID(ctx context.Context, id int64) (domain.User, error) {
	var user domain.User
	err := r.pool.QueryRow(ctx, getByIDSQL, id).
		Scan(&user.ID, &user.Email, &user.PasswordHash, &user.CreatedAt)
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	return user, nil
}
