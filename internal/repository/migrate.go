package repository

import (
	"context"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// createMigrationsTable создаёт служебную таблицу учёта применённых миграций.
// Таблица не описана в migrations/000001_init.up.sql намеренно: она нужна до
// применения любой миграции.
const createMigrationsTable = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    TEXT PRIMARY KEY,
	applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`

// MigrationOptions управляют применением миграций.
type MigrationOptions struct {
	// SeedDev включает миграции с тестовыми данными (*_seed_*.up.sql).
	// Они применяются только при APP_ENV=dev (подраздел 2.43).
	SeedDev bool
}

// RunMigrations применяет невыполненные миграции по порядку имён файлов.
//
// Каждая миграция выполняется в транзакции вместе с записью в
// schema_migrations: если SQL завершился ошибкой, схема и учёт остаются
// согласованными. Повторный запуск ничего не делает.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool, files fs.FS, opts MigrationOptions) ([]string, error) {
	if _, err := pool.Exec(ctx, createMigrationsTable); err != nil {
		return nil, fmt.Errorf("repository: создание таблицы миграций: %w", err)
	}

	names, err := fs.Glob(files, "*.up.sql")
	if err != nil {
		return nil, fmt.Errorf("repository: список миграций: %w", err)
	}
	sort.Strings(names)

	applied := make([]string, 0, len(names))
	for _, name := range names {
		if strings.Contains(name, "_seed_") && !opts.SeedDev {
			continue
		}
		version := strings.TrimSuffix(name, ".up.sql")

		var exists bool
		if err := pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, version,
		).Scan(&exists); err != nil {
			return applied, fmt.Errorf("repository: проверка миграции %s: %w", name, err)
		}
		if exists {
			continue
		}

		script, err := fs.ReadFile(files, name)
		if err != nil {
			return applied, fmt.Errorf("repository: чтение миграции %s: %w", name, err)
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			return applied, fmt.Errorf("repository: начало транзакции %s: %w", name, err)
		}
		// SQL без аргументов выполняется простым протоколом, поэтому файл
		// может содержать несколько команд.
		if _, err := tx.Exec(ctx, string(script)); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("repository: применение миграции %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("repository: учёт миграции %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return applied, fmt.Errorf("repository: фиксация миграции %s: %w", name, err)
		}
		applied = append(applied, version)
	}
	return applied, nil
}
