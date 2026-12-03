// Package config читает и проверяет настройки сервера из переменных окружения
// (файл .env подхватывается в режиме разработки).
//
// Значения секретов в исходном коде отсутствуют (NFR-04): если обязательная
// настройка не задана, сервер завершается с понятным сообщением ещё до запуска
// HTTP-сервера.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Значения по умолчанию для необязательных настроек.
const (
	DefaultHTTPAddr     = ":8080"
	DefaultRateLimit    = 10
	DefaultLLMTimeout   = 60 * time.Second
	DefaultLLMModel     = "gpt-4o-mini"
	DefaultLLMAPIURL    = "https://api.openai.com/v1/chat/completions"
	DefaultTokenTTL     = 24 * time.Hour
	MinJWTSecretLength  = 16
	MinRateLimitPerHour = 1
	MaxRateLimitPerHour = 10000
	MinLLMTimeout       = time.Second
	MaxLLMTimeout       = 5 * time.Minute

	EnvAppEnvDev  = "dev"
	StorePostgres = "postgres"
	StoreMemory   = "memory"

	// Провайдеры LLM
	ProviderOpenAI     = "openai"
	ProviderFake       = "fake"
	ProviderOpenRouter = "openrouter"
	ProviderGroq       = "groq"
	ProviderGemini     = "gemini"

	// OpenRouter — агрегатор с бесплатными моделями (суффикс :free)
	DefaultOpenRouterAPIURL = "https://openrouter.ai/api/v1/chat/completions"
	DefaultOpenRouterModel  = "meta-llama/llama-3.3-70b-instruct:free"

	// Groq — быстрый инференс, бесплатный лимит
	DefaultGroqAPIURL = "https://api.groq.com/openai/v1/chat/completions"
	DefaultGroqModel  = "llama-3.3-70b-versatile"

	// Google Gemini через OpenAI-совместимый эндпоинт
	DefaultGeminiAPIURL = "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
	DefaultGeminiModel  = "gemini-2.0-flash"

	DemoJWTSecret        = "demo-only-secret-please-change-me"
	demoJWTSecretWarning = "демонстрационный режим: используется встроенный секрет JWT"
)

// LLMConfig – настройки адаптера внешней модели.
type LLMConfig struct {
	// Provider – openai (реальный поставщик) или fake (учебная заглушка).
	Provider string
	// APIURL – полный адрес конечной точки chat/completions.
	APIURL string
	// APIKey – ключ доступа, в код и в git не попадает (NFR-04).
	APIKey string
	// Model – имя модели, например gpt-4o-mini.
	Model string
	// Timeout – общий тайм-аут одного обращения к модели.
	Timeout time.Duration
}

// Config – все настройки приложения.
type Config struct {
	// AppEnv – окружение: dev (включает тестовые данные) или prod.
	AppEnv string
	// HTTPAddr – адрес прослушивания, по умолчанию :8080.
	HTTPAddr string
	// DatabaseURL – строка подключения PostgreSQL.
	DatabaseURL string
	// JWTSecret – ключ подписи токенов.
	JWTSecret string
	// CookieSecure включает атрибут Secure у cookie (только за HTTPS).
	CookieSecure bool
	// Store – источник данных: postgres или memory (демонстрационный режим).
	Store string
	// RateLimit – сколько генераций в час разрешено одному пользователю.
	RateLimit int
	// LLMTimeout – общий тайм-аут генерации, включая повторы.
	LLMTimeout time.Duration
	// LLM – настройки поставщика модели.
	LLM LLMConfig
	// Demo – признак демонстрационного режима (флаг -demo).
	Demo bool
	// Warnings – некритичные замечания к настройкам (например, демо-секрет).
	Warnings []string
}

// Options управляют загрузкой настроек.
type Options struct {
	// Demo включает демонстрационный режим: хранилище в памяти, FakeProvider
	// и встроенный секрет JWT, чтобы проект запускался одной командой.
	Demo bool
}

// Load читает .env (если он есть), затем переменные окружения и проверяет
// результат. Порядок важен: переменные окружения имеют приоритет над файлом.
func Load(opts Options) (Config, error) {
	// Отсутствие .env – нормальная ситуация: на сервере настройки приходят
	// из окружения, а локально файл создаётся из .env.example.
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		var pathErr *os.PathError
		if !errors.As(err, &pathErr) {
			return Config{}, fmt.Errorf("config: чтение .env: %w", err)
		}
	}

	cfg := Config{
		AppEnv:       envString("APP_ENV", EnvAppEnvDev),
		HTTPAddr:     envString("HTTP_ADDR", DefaultHTTPAddr),
		DatabaseURL:  strings.TrimSpace(os.Getenv("DATABASE_URL")),
		JWTSecret:    strings.TrimSpace(os.Getenv("JWT_SECRET")),
		CookieSecure: envBool("COOKIE_SECURE", false),
		Store:        strings.ToLower(envString("STORE", StorePostgres)),
		RateLimit:    DefaultRateLimit,
		LLMTimeout:   DefaultLLMTimeout,
		Demo:         opts.Demo,
		LLM: LLMConfig{
			Provider: strings.ToLower(envString("LLM_PROVIDER", ProviderOpenAI)),
			APIURL:   envString("LLM_API_URL", DefaultLLMAPIURL),
			APIKey:   strings.TrimSpace(os.Getenv("LLM_API_KEY")),
			Model:    envString("LLM_MODEL", DefaultLLMModel),
			Timeout:  DefaultLLMTimeout,
		},
	}

	var err error
	if cfg.RateLimit, err = envInt("RATE_LIMIT_PER_HOUR", DefaultRateLimit); err != nil {
		return Config{}, err
	}
	if cfg.LLMTimeout, err = envDuration("LLM_TIMEOUT", DefaultLLMTimeout); err != nil {
		return Config{}, err
	}
	cfg.LLM.Timeout = cfg.LLMTimeout

	if opts.Demo && cfg.Store != StoreMemory {
		cfg.Store = StoreMemory
	}
	if opts.Demo && cfg.LLM.Provider == "" {
		cfg.LLM.Provider = ProviderFake
	}
	if opts.Demo && cfg.LLM.Provider == ProviderOpenAI && cfg.LLM.APIKey == "" {
		// Чтобы демонстрация работала без ключа, подменяем поставщика заглушкой.
		cfg.LLM.Provider = ProviderFake
	}
	if opts.Demo && cfg.JWTSecret == "" {
		cfg.JWTSecret = DemoJWTSecret
		cfg.Warnings = append(cfg.Warnings, demoJWTSecretWarning)
	}
	if opts.Demo && cfg.AppEnv == "" {
		cfg.AppEnv = EnvAppEnvDev
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate проверяет обязательные настройки и допустимость значений.
func (c Config) Validate() error {
	if c.Store != StorePostgres && c.Store != StoreMemory {
		return fmt.Errorf("config: STORE=%q: допустимы значения %q и %q", c.Store, StorePostgres, StoreMemory)
	}
	if c.Store == StorePostgres && c.DatabaseURL == "" {
		return errors.New("config: не задан DATABASE_URL – укажите строку подключения PostgreSQL " +
			"(например, postgres://studyai:studyai@localhost:5432/studyai?sslmode=disable) " +
			"или запустите демонстрационный режим: go run ./cmd/server -demo")
	}
	switch {
	case c.JWTSecret == "":
		return errors.New("config: не задан JWT_SECRET – укажите случайную строку не короче 16 символов")
	case len(c.JWTSecret) < MinJWTSecretLength:
		return fmt.Errorf("config: JWT_SECRET короче %d символов – используйте более длинный ключ", MinJWTSecretLength)
	}
	if c.RateLimit < MinRateLimitPerHour || c.RateLimit > MaxRateLimitPerHour {
		return fmt.Errorf("config: RATE_LIMIT_PER_HOUR=%d: допустимо от %d до %d",
			c.RateLimit, MinRateLimitPerHour, MaxRateLimitPerHour)
	}
	if c.LLMTimeout < MinLLMTimeout || c.LLMTimeout > MaxLLMTimeout {
		return fmt.Errorf("config: LLM_TIMEOUT=%s: допустимо от %s до %s",
			c.LLMTimeout, MinLLMTimeout, MaxLLMTimeout)
	}
	if c.HTTPAddr == "" {
		return errors.New("config: не задан HTTP_ADDR")
	}
	switch c.LLM.Provider {
	case ProviderOpenAI:
		// У OpenAI дефолты есть, но оставляем строгость как было — на ваше усмотрение.
		if c.LLM.APIKey == "" {
			return errors.New("config: не задан LLM_API_KEY – ключ поставщика модели обязателен " +
				"при LLM_PROVIDER=openai; для работы без ключа используйте LLM_PROVIDER=fake")
		}
		if c.LLM.APIURL == "" {
			return errors.New("config: не задан LLM_API_URL")
		}
		if c.LLM.Model == "" {
			return errors.New("config: не задан LLM_MODEL")
		}

	case ProviderOpenRouter, ProviderGroq, ProviderGemini:
		// URL и модель подставятся из дефолтов в llm.New, если пустые.
		// Обязателен только ключ.
		if c.LLM.APIKey == "" {
			return fmt.Errorf("config: не задан LLM_API_KEY – ключ обязателен при LLM_PROVIDER=%s",
				c.LLM.Provider)
		}

	case ProviderFake:
		// без ключа и URL

	default:
		return fmt.Errorf("config: LLM_PROVIDER=%q: допустимы значения %q, %q, %q, %q и %q",
			c.LLM.Provider,
			ProviderOpenAI, ProviderFake,
			ProviderOpenRouter, ProviderGroq, ProviderGemini)
	}
	return nil
}

// envString читает строковую настройку и подставляет значение по умолчанию.
func envString(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

// envInt читает целочисленную настройку.
func envInt(name string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("config: %s=%q: ожидается целое число", name, raw)
	}
	return value, nil
}

// envBool читает логическую настройку: допускаются 1/0, true/false, yes/no.
func envBool(name string, fallback bool) bool {
	raw := strings.ToLower(strings.TrimSpace(os.Getenv(name)))
	switch raw {
	case "":
		return fallback
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

// envDuration читает настройку длительности: 60s, 2m, 1h.
func envDuration(name string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("config: %s=%q: ожидается длительность вида 60s или 2m", name, raw)
	}
	return value, nil
}
