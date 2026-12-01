// Command server – точка входа серверной части StudyAI.
//
// Здесь и только здесь собираются зависимости: пул соединений, репозитории,
// LLM-клиент, сервисы, обработчики и маршруты (подраздел 2.46). Глобальных
// переменных нет, все зависимости передаются в конструкторы.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"studyai/internal/auth"
	"studyai/internal/config"
	"studyai/internal/httpapi"
	"studyai/internal/llm"
	"studyai/internal/repository"
	"studyai/internal/service"
	"studyai/migrations"
)

func main() {
	demo := flag.Bool("demo", false,
		"демонстрационный режим: хранилище в памяти и FakeProvider, без PostgreSQL и ключа API")
	migrateOnly := flag.Bool("migrate", false,
		"применить миграции к базе из DATABASE_URL и выйти (без запуска HTTP-сервера)")
	flag.Parse()

	if err := run(*demo, *migrateOnly); err != nil {
		// slog может быть ещё не настроен, поэтому сообщение выводится напрямую.
		fmt.Fprintf(os.Stderr, "ошибка запуска: %v\n", err)
		os.Exit(1)
	}
}

// run загружает настройки, собирает приложение и запускает HTTP-сервер до
// получения сигнала завершения.
func run(demo, migrateOnly bool) error {
	cfg, err := config.Load(config.Options{Demo: demo})
	if err != nil {
		return err
	}

	log := newLogger(cfg.AppEnv)
	slog.SetDefault(log)

	log.Info("запуск StudyAI",
		"env", cfg.AppEnv,
		"store", cfg.Store,
		"llm_provider", cfg.LLM.Provider,
		"rate_limit_per_hour", cfg.RateLimit,
		"llm_timeout", cfg.LLMTimeout.String(),
	)
	for _, warning := range cfg.Warnings {
		log.Warn(warning)
	}

	ctx := context.Background()

	// Хранилище: либо PostgreSQL с миграциями, либо память для демонстрации.
	var (
		userStore     service.UserStore
		materialStore service.MaterialStore
		requestStore  service.RequestCounter
		pool          *pgxpool.Pool
	)

	switch cfg.Store {
	case config.StoreMemory:
		store := repository.NewMemoryStore()
		userStore, materialStore, requestStore = store.Users(), store.Materials(), store.Requests()
		log.Warn("хранилище в памяти: данные не сохраняются после остановки сервера")
	case config.StorePostgres:
		openedPool, err := repository.NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			return err
		}
		pool = openedPool
		defer pool.Close()

		applied, err := repository.RunMigrations(ctx, pool, migrations.Files,
			repository.MigrationOptions{SeedDev: cfg.AppEnv == config.EnvAppEnvDev})
		if err != nil {
			return err
		}
		if len(applied) > 0 {
			log.Info("применены миграции", "versions", applied)
		} else {
			log.Info("схема БД актуальна, новых миграций нет")
		}

		userStore = repository.NewUserRepository(pool)
		materialStore = repository.NewMaterialRepository(pool)
		requestStore = repository.NewRequestRepository(pool)
	default:
		return fmt.Errorf("неизвестное хранилище %q", cfg.Store)
	}

	if migrateOnly {
		log.Info("миграции применены, выход по флагу -migrate")
		return nil
	}

	provider, err := llm.New(llm.Options{
		Provider: cfg.LLM.Provider,
		APIURL:   cfg.LLM.APIURL,
		APIKey:   cfg.LLM.APIKey,
		Model:    cfg.LLM.Model,
	})
	if err != nil {
		return err
	}
	log.Info("адаптер модели готов", "provider", cfg.LLM.Provider, "model", cfg.LLM.Model)

	tokens := auth.NewTokenManager(cfg.JWTSecret, config.DefaultTokenTTL)

	authService := service.NewAuthService(userStore, tokens)
	generationService := service.NewGenerationService(provider, requestStore, cfg.RateLimit, cfg.LLMTimeout, log)
	materialService := service.NewMaterialService(materialStore)

	routerOptions := []httpapi.RouterOption{httpapi.WithWebDir("web/dist")}
	if pool != nil {
		routerOptions = append(routerOptions, httpapi.WithHealthChecker(pool))
	}
	router := httpapi.NewRouter(authService, generationService, materialService, tokens, log, cfg, routerOptions...)

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		// Срок записи ответа больше общего тайм-аута генерации: иначе
		// соединение оборвалось бы до того, как модель вернёт ответ.
		WriteTimeout: cfg.LLMTimeout + 30*time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Контекст отменяется по Ctrl+C (SIGINT) или SIGTERM.
	stopCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		log.Info("HTTP-сервер слушает", "addr", cfg.HTTPAddr, "url", publicURL(cfg.HTTPAddr))
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("HTTP-сервер: %w", err)
	case <-stopCtx.Done():
		log.Info("получен сигнал завершения: дожидаемся активных запросов")
	}

	// Новые запросы больше не принимаются, текущие получают до 10 секунд.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("корректное завершение не удалось, соединения закрываются принудительно", "err", err)
	}
	log.Info("сервер остановлен")
	return nil
}

// newLogger создаёт журнал: текстовый для разработки и JSON для production,
// чтобы строки было удобно собирать и искать (NFR-06).
func newLogger(env string) *slog.Logger {
	options := &slog.HandlerOptions{Level: slog.LevelInfo}
	if env == config.EnvAppEnvDev {
		return slog.New(slog.NewTextHandler(os.Stdout, options))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, options))
}

// publicURL возвращает адрес для сообщения в журнале: «:8080» означает «все
// интерфейсы», поэтому в ссылке используется localhost.
func publicURL(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "http://localhost" + addr
	}
	return "http://" + addr
}
