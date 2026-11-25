package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"studyai/internal/auth"
	"studyai/internal/config"
	"studyai/internal/httpapi"
	"studyai/internal/llm"
	"studyai/internal/repository"
	"studyai/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// 1. Пул соединений и миграции
	pool, err := repository.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("db pool init failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := repository.RunMigrations(cfg.DatabaseURL, cfg.AppEnv == "dev"); err != nil {
		logger.Error("migrations failed", "err", err)
		os.Exit(1)
	}

	// 2. Репозитории
	users := repository.NewUserRepository(pool)
	materials := repository.NewMaterialRepository(pool)
	requests := repository.NewRequestRepository(pool)

	// 3. Инфраструктура: LLM-адаптер, JWT
	provider, err := llm.New(cfg.LLM)
	if err != nil {
		logger.Error("llm init failed", "err", err)
		os.Exit(1)
	}
	tokens := auth.NewTokenManager(cfg.JWTSecret, 24*time.Hour)

	// 4. Сервисы
	authSvc := service.NewAuthService(users, tokens)
	genSvc := service.NewGenerationService(provider, requests, cfg.RateLimitPerHour, cfg.LLMTimeout, logger)
	matSvc := service.NewMaterialService(materials)

	// 5. Маршруты
	router := httpapi.NewRouter(httpapi.Deps{
		Auth: authSvc, Gen: genSvc, Materials: matSvc,
		Tokens: tokens, Pool: pool, Logger: logger,
		CookieSecure: cfg.CookieSecure,
		StaticDir:    "web/dist",
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	// 6. Запуск и корректное завершение по SIGINT/SIGTERM
	go func() {
		logger.Info("server starting", "addr", cfg.HTTPAddr, "env", cfg.AppEnv, "llm", cfg.LLM.Provider)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("listen failed", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	logger.Info("shutting down")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown error", "err", err)
	}
	logger.Info("server stopped")
}
