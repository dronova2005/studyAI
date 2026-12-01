package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"studyai/internal/domain"
)

// Коды ошибок PostgreSQL, которые переводятся в ошибки предметной области.
const (
	codeUniqueViolation     = "23505" // unique_violation
	codeCheckViolation      = "23514" // check_violation
	codeForeignKeyViolation = "23503" // foreign_key_violation
)

// NewPool создаёт пул соединений PostgreSQL и проверяет подключение.
//
// Пул открывается сразу, а реальное подключение проверяется командой Ping:
// сервер должен сообщить об ошибке при старте, а не при первом запросе
// пользователя. Размер пула ограничен 10 соединениями (NFR-01).
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("repository: разбор DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute
	cfg.HealthCheckPeriod = time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("repository: создание пула соединений: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("repository: подключение к PostgreSQL: %w "+
			"(проверьте, что база запущена: docker compose up -d)", err)
	}
	return pool, nil
}

// mapErr переводит ошибки PostgreSQL в ошибки пакета domain, чтобы верхние
// слои не зависели от драйвера (подраздел 2.44).
//
// Благодаря этому повторная регистрация адреса и повторное сохранение
// материала дают понятную ошибку ErrDuplicate (ответ 409), а не аварийное
// завершение обработки запроса.
func mapErr(err error) error {
	if err == nil {
		return nil
	}

	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.ErrNotFound
	case errors.As(err, &pgErr):
		switch pgErr.Code {
		case codeUniqueViolation:
			return domain.ErrDuplicate
		case codeCheckViolation:
			return domain.ErrValidation
		case codeForeignKeyViolation:
			// Ссылка на несуществующего пользователя: данные недопустимы,
			// но сервер продолжает работу (таблица 40).
			return fmt.Errorf("repository: нарушена ссылочная целостность: %w", domain.ErrValidation)
		}
	}
	return fmt.Errorf("repository: %w", err)
}
