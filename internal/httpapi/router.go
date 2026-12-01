package httpapi

import (
	"context"
	_ "embed"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"studyai/internal/auth"
	"studyai/internal/config"
	"studyai/internal/service"
)

// demoPage – демонстрационная страница, которая показывается, когда собранной
// клиентской части (web/dist) ещё нет. Она позволяет проверить API в браузере
// без установки Node.js; полноценный интерфейс React – следующая работа.
//
//go:embed demo.html
var demoPage []byte

// HealthChecker проверяет доступность источника данных.
// Пул pgxpool реализует этот интерфейс методом Ping.
type HealthChecker interface {
	Ping(ctx context.Context) error
}

// RouterOption донастраивает маршрутизатор.
type RouterOption func(*routerOptions)

// routerOptions – необязательные зависимости маршрутизатора.
type routerOptions struct {
	health      HealthChecker
	webDir      string
	demoEnabled bool
}

// WithHealthChecker подключает проверку БД в GET /api/health.
func WithHealthChecker(checker HealthChecker) RouterOption {
	return func(o *routerOptions) { o.health = checker }
}

// WithWebDir задаёт каталог собранной клиентской части (по умолчанию web/dist).
func WithWebDir(dir string) RouterOption {
	return func(o *routerOptions) { o.webDir = dir }
}

// NewRouter собирает маршруты REST API и раздачу статических файлов.
//
// Он единственное место, где известны адреса всех конечных точек: сервисы не
// знают о HTTP, а обработчики – о других обработчиках.
func NewRouter(
	authSvc *service.AuthService,
	genSvc *service.GenerationService,
	matSvc *service.MaterialService,
	tokens *auth.TokenManager,
	log *slog.Logger,
	cfg config.Config,
	opts ...RouterOption,
) *gin.Engine {
	options := routerOptions{webDir: "web/dist", demoEnabled: true}
	for _, opt := range opts {
		opt(&options)
	}

	// В production режим Gin Release убирает отладочные сообщения из вывода.
	if cfg.AppEnv != config.EnvAppEnvDev {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(requestLogger(log), recoverPanic(log))

	authHandlers := newAuthHandler(authSvc, tokens, cfg, log)
	generateHandlers := newGenerateHandler(genSvc, log)
	materialHandlers := newMaterialHandler(matSvc, log)
	mw := &middleware{tokens: tokens, log: log}

	api := router.Group("/api")
	api.GET("/health", healthHandler(options.health, cfg, log))

	authGroup := api.Group("/auth")
	authGroup.POST("/register", authHandlers.register)
	authGroup.POST("/login", authHandlers.login)
	authGroup.POST("/logout", authHandlers.logout)
	authGroup.GET("/me", mw.requireAuth(), authHandlers.me)

	// Все маршруты ниже требуют действующий токен: идентификатор пользователя
	// берётся из него, а не из тела запроса (NFR-05).
	protected := api.Group("")
	protected.Use(mw.requireAuth())
	protected.POST("/generate", generateHandlers.generate)
	protected.POST("/materials", materialHandlers.save)
	protected.GET("/materials", materialHandlers.list)
	protected.GET("/materials/:id", materialHandlers.get)
	protected.DELETE("/materials/:id", materialHandlers.delete)

	mountWeb(router, options, log)
	return router
}

// healthHandler возвращает состояние сервера и источника данных.
// Если БД недоступна, сервер отвечает 503: этого достаточно для проверки в
// Docker Compose и в системах мониторинга.
func healthHandler(checker HealthChecker, cfg config.Config, log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		dbStatus := "ok"
		switch {
		case cfg.Store == config.StoreMemory:
			dbStatus = "memory"
		case checker != nil:
			ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
			defer cancel()
			if err := checker.Ping(ctx); err != nil {
				log.Error("health check failed", "err", err)
				dbStatus = "unavailable"
			}
		}

		status := "ok"
		code := http.StatusOK
		if dbStatus == "unavailable" {
			status = "degraded"
			code = http.StatusServiceUnavailable
		}
		c.JSON(code, healthResponse{Status: status, DB: dbStatus, Env: cfg.AppEnv})
	}
}

// mountWeb подключает раздачу клиентской части.
//
// Если каталог web/dist собран (npm run build), сервер раздаёт SPA и все
// неизвестные пути отдают index.html – так работают маршруты React Router при
// обновлении страницы. Если сборки нет, отдаётся демонстрационная страница.
func mountWeb(router *gin.Engine, options routerOptions, log *slog.Logger) {
	indexPath := filepath.Join(options.webDir, "index.html")
	if info, err := os.Stat(indexPath); err == nil && !info.IsDir() {
		assetsDir := filepath.Join(options.webDir, "assets")
		if info, err := os.Stat(assetsDir); err == nil && info.IsDir() {
			router.Static("/assets", assetsDir)
		}
		router.StaticFile("/favicon.ico", filepath.Join(options.webDir, "favicon.ico"))

		router.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				c.JSON(http.StatusNotFound, errorResponse{
					Error:   codeNotFound,
					Message: "маршрут не найден",
				})
				return
			}
			c.File(indexPath)
		})
		log.Info("раздача клиентской части", "dir", options.webDir)
		return
	}

	if options.demoEnabled {
		router.GET("/", func(c *gin.Context) {
			c.Data(http.StatusOK, "text/html; charset=utf-8", demoPage)
		})
		log.Info("web/dist не найден: используется демонстрационная страница")
	}

	router.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, errorResponse{
				Error:   codeNotFound,
				Message: "маршрут не найден",
			})
			return
		}
		c.JSON(http.StatusNotFound, errorResponse{
			Error:   codeNotFound,
			Message: "страница не найдена: соберите клиентскую часть командой npm run build в каталоге web",
		})
	})
}
