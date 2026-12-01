package config

import (
	"strings"
	"testing"
	"time"
)

// clearEnv убирает влияние переменных окружения и .env на результат теста.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"DATABASE_URL", "JWT_SECRET", "STORE", "APP_ENV", "HTTP_ADDR",
		"COOKIE_SECURE", "RATE_LIMIT_PER_HOUR", "LLM_PROVIDER", "LLM_API_URL",
		"LLM_API_KEY", "LLM_MODEL", "LLM_TIMEOUT", "LLM_FAKE_MODE",
	} {
		t.Setenv(name, "")
	}
}

// TestLoadRequiresDatabaseURL проверяет, что без DATABASE_URL сервер не
// запускается, а сообщение объясняет, что делать (NFR-04).
func TestLoadRequiresDatabaseURL(t *testing.T) {
	clearEnv(t)
	t.Setenv("JWT_SECRET", "test-secret-0123456789")

	_, err := Load(Options{})
	if err == nil {
		t.Fatal("ожидалась ошибка об отсутствии DATABASE_URL")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("сообщение должно упоминать DATABASE_URL: %v", err)
	}
	if !strings.Contains(err.Error(), "-demo") {
		t.Fatalf("сообщение должно подсказывать демонстрационный режим: %v", err)
	}
}

// TestLoadRequiresJWTSecret проверяет обязательность ключа подписи токенов.
func TestLoadRequiresJWTSecret(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/studyai?sslmode=disable")

	_, err := Load(Options{})
	if err == nil {
		t.Fatal("ожидалась ошибка об отсутствии JWT_SECRET")
	}
	if !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("сообщение должно упоминать JWT_SECRET: %v", err)
	}
}

// TestLoadRejectsShortJWTSecret проверяет минимальную длину ключа.
func TestLoadRejectsShortJWTSecret(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/studyai?sslmode=disable")
	t.Setenv("JWT_SECRET", "short")

	if _, err := Load(Options{}); err == nil {
		t.Fatal("ожидалась ошибка о коротком ключе")
	}
}

// TestLoadDemo проверить, что демонстрационный режим запускается без базы и
// без ключа API: хранилище в памяти, поставщик fake, секрет по умолчанию.
func TestLoadDemo(t *testing.T) {
	clearEnv(t)

	cfg, err := Load(Options{Demo: true})
	if err != nil {
		t.Fatalf("демонстрационный режим не должен требовать настроек: %v", err)
	}
	if cfg.Store != StoreMemory {
		t.Fatalf("хранилище: %q", cfg.Store)
	}
	if cfg.LLM.Provider != ProviderFake {
		t.Fatalf("поставщик модели: %q", cfg.LLM.Provider)
	}
	if cfg.JWTSecret != DemoJWTSecret {
		t.Fatalf("секрет JWT: %q", cfg.JWTSecret)
	}
	if len(cfg.Warnings) == 0 {
		t.Fatal("ожидалось предупреждение о демонстрационном секрете")
	}
	if cfg.RateLimit != DefaultRateLimit {
		t.Fatalf("лимит: %d", cfg.RateLimit)
	}
	if cfg.LLMTimeout != DefaultLLMTimeout {
		t.Fatalf("тайм-аут: %s", cfg.LLMTimeout)
	}
}

// TestLoadDefaults проверяет значения по умолчанию из таблицы 35.
func TestLoadDefaults(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/studyai?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret-0123456789")
	t.Setenv("LLM_PROVIDER", "openai")
	t.Setenv("LLM_API_KEY", "sk-test")

	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if cfg.HTTPAddr != DefaultHTTPAddr {
		t.Fatalf("адрес: %q", cfg.HTTPAddr)
	}
	if cfg.CookieSecure {
		t.Fatal("COOKIE_SECURE по умолчанию должен быть false: иначе cookie не работает по HTTP")
	}
	if cfg.Store != StorePostgres {
		t.Fatalf("хранилище: %q", cfg.Store)
	}
	if cfg.LLM.Model != DefaultLLMModel {
		t.Fatalf("модель: %q", cfg.LLM.Model)
	}
	if cfg.LLM.APIURL != DefaultLLMAPIURL {
		t.Fatalf("адрес API: %q", cfg.LLM.APIURL)
	}
}

// TestLoadRejectsUnknownProvider проверяет проверку LLM_PROVIDER.
func TestLoadRejectsUnknownProvider(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/studyai?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret-0123456789")
	t.Setenv("LLM_PROVIDER", "yandex")

	if _, err := Load(Options{}); err == nil {
		t.Fatal("ожидалась ошибка о неизвестном поставщике")
	}
}

// TestLoadRequiresAPIKeyForOpenAI проверяет, что реальный поставщик не
// запускается без ключа: иначе первый же запрос вернул бы 401.
func TestLoadRequiresAPIKeyForOpenAI(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/studyai?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret-0123456789")
	t.Setenv("LLM_PROVIDER", "openai")

	_, err := Load(Options{})
	if err == nil {
		t.Fatal("ожидалась ошибка об отсутствии LLM_API_KEY")
	}
	if !strings.Contains(err.Error(), "LLM_API_KEY") {
		t.Fatalf("сообщение должно упоминать LLM_API_KEY: %v", err)
	}
}

// TestLoadParsesLimits проверяет разбор числовых и временных настроек.
func TestLoadParsesLimits(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/studyai?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret-0123456789")
	t.Setenv("LLM_PROVIDER", "fake")
	t.Setenv("RATE_LIMIT_PER_HOUR", "25")
	t.Setenv("LLM_TIMEOUT", "90s")
	t.Setenv("COOKIE_SECURE", "true")

	cfg, err := Load(Options{})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if cfg.RateLimit != 25 {
		t.Fatalf("лимит: %d", cfg.RateLimit)
	}
	if cfg.LLMTimeout != 90*time.Second {
		t.Fatalf("тайм-аут: %s", cfg.LLMTimeout)
	}
	if !cfg.CookieSecure {
		t.Fatal("COOKIE_SECURE=true не разобран")
	}
}

// TestLoadRejectsBadLimit проверяет сообщение о неверном формате числа.
func TestLoadRejectsBadLimit(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/studyai?sslmode=disable")
	t.Setenv("JWT_SECRET", "test-secret-0123456789")
	t.Setenv("RATE_LIMIT_PER_HOUR", "десять")

	if _, err := Load(Options{}); err == nil {
		t.Fatal("ожидалась ошибка о неверном числе")
	}
}
