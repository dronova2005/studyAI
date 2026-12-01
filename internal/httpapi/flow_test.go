package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"studyai/internal/auth"
	"studyai/internal/config"
	"studyai/internal/llm"
	"studyai/internal/repository"
	"studyai/internal/service"
)

// testServer – маршрутизатор с хранилищем в памяти и учебной заглушкой модели.
// Так проверяется вся цепочка «обработчик → сервис → репозиторий» без
// PostgreSQL и без обращения к реальной модели.
type testServer struct {
	server *httptest.Server
	client *http.Client
}

// newTestServer собирает тестовое окружение.
func newTestServer(t *testing.T, rateLimit int, provider llm.Provider) *testServer {
	t.Helper()

	cfg := config.Config{
		AppEnv:       config.EnvAppEnvDev,
		HTTPAddr:     DefaultTestAddr,
		JWTSecret:    "test-secret-0123456789",
		Store:        config.StoreMemory,
		RateLimit:    rateLimit,
		LLMTimeout:   500 * time.Millisecond,
		CookieSecure: false,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	store := repository.NewMemoryStore()
	tokens := auth.NewTokenManager(cfg.JWTSecret, time.Hour)

	authSvc := service.NewAuthService(store.Users(), tokens)
	genSvc := service.NewGenerationService(provider, store.Requests(), cfg.RateLimit, cfg.LLMTimeout, logger)
	matSvc := service.NewMaterialService(store.Materials())

	router := NewRouter(authSvc, genSvc, matSvc, tokens, logger, cfg)

	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}

	return &testServer{server: server, client: &http.Client{Jar: jar}}
}

// DefaultTestAddr – адрес, который подставляется в настройки теста.
const DefaultTestAddr = ":0"

// do выполняет запрос и проверяет код ответа.
func (s *testServer) do(t *testing.T, method, path string, body any, wantStatus int) map[string]any {
	t.Helper()

	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("сериализация тела запроса: %v", err)
		}
		reader = bytes.NewReader(raw)
	}

	req, err := http.NewRequest(method, s.server.URL+path, reader)
	if err != nil {
		t.Fatalf("создание запроса: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("чтение ответа: %v", err)
	}
	if resp.StatusCode != wantStatus {
		t.Fatalf("%s %s: код %d, ожидался %d, тело: %s", method, path, resp.StatusCode, wantStatus, data)
	}

	if len(data) == 0 {
		return map[string]any{}
	}
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatalf("%s %s: ответ не JSON: %v (%s)", method, path, err, data)
	}
	return parsed
}

// TestFlow регистрация → генерация → сохранение → поиск → удаление.
func TestFlow(t *testing.T) {
	s := newTestServer(t, 10, llm.NewFake(llm.FakeModeOK))

	t.Run("health", func(t *testing.T) {
		body := s.do(t, http.MethodGet, "/api/health", nil, http.StatusOK)
		if body["status"] != "ok" {
			t.Fatalf("статус: %v", body["status"])
		}
		if body["db"] != "memory" {
			t.Fatalf("источник данных: %v", body["db"])
		}
	})

	t.Run("me без токена", func(t *testing.T) {
		s.do(t, http.MethodGet, "/api/auth/me", nil, http.StatusUnauthorized)
	})

	t.Run("регистрация", func(t *testing.T) {
		body := s.do(t, http.MethodPost, "/api/auth/register", map[string]any{
			"email":    "Teacher@Example.com",
			"password": "password123",
		}, http.StatusCreated)

		user, ok := body["user"].(map[string]any)
		if !ok {
			t.Fatalf("в ответе нет пользователя: %v", body)
		}
		if user["email"] != "teacher@example.com" {
			t.Fatalf("адрес не приведён к нижнему регистру: %v", user["email"])
		}
		if _, exists := user["password_hash"]; exists {
			t.Fatal("хэш пароля попал в ответ")
		}
	})

	t.Run("повторная регистрация", func(t *testing.T) {
		body := s.do(t, http.MethodPost, "/api/auth/register", map[string]any{
			"email":    "teacher@example.com",
			"password": "password123",
		}, http.StatusConflict)
		if body["error"] != codeDuplicate {
			t.Fatalf("код ошибки: %v", body["error"])
		}
	})

	t.Run("me с токеном", func(t *testing.T) {
		body := s.do(t, http.MethodGet, "/api/auth/me", nil, http.StatusOK)
		user := body["user"].(map[string]any)
		if user["email"] != "teacher@example.com" {
			t.Fatalf("пользователь: %v", user["email"])
		}
	})

	var generated map[string]any

	t.Run("генерация теста", func(t *testing.T) {
		body := s.do(t, http.MethodPost, "/api/generate", map[string]any{
			"topic":          "Индексы в PostgreSQL",
			"level":          "intermediate",
			"type":           "test",
			"question_count": 5,
		}, http.StatusOK)

		if body["remaining"] != float64(9) {
			t.Fatalf("остаток лимита: %v", body["remaining"])
		}
		if body["attempts"] != float64(1) {
			t.Fatalf("попыток: %v", body["attempts"])
		}
		content, ok := body["content"].(map[string]any)
		if !ok {
			t.Fatalf("в ответе нет содержимого: %v", body)
		}
		questions, ok := content["questions"].([]any)
		if !ok || len(questions) != 5 {
			t.Fatalf("вопросов: %v", content["questions"])
		}
		generated = body
	})

	t.Run("генерация с пустой темой", func(t *testing.T) {
		body := s.do(t, http.MethodPost, "/api/generate", map[string]any{
			"topic":          "   ",
			"level":          "basic",
			"type":           "notes",
			"question_count": 0,
		}, http.StatusBadRequest)
		if body["error"] != codeValidation || body["field"] != "topic" {
			t.Fatalf("ответ: %v", body)
		}
	})

	var materialID float64

	t.Run("сохранение материала", func(t *testing.T) {
		body := s.do(t, http.MethodPost, "/api/materials", map[string]any{
			"topic":   generated["topic"],
			"level":   generated["level"],
			"type":    generated["type"],
			"content": generated["content"],
		}, http.StatusCreated)

		id, ok := body["id"].(float64)
		if !ok || id <= 0 {
			t.Fatalf("идентификатор: %v", body["id"])
		}
		materialID = id
	})

	t.Run("повторное сохранение", func(t *testing.T) {
		body := s.do(t, http.MethodPost, "/api/materials", map[string]any{
			"topic":   generated["topic"],
			"level":   generated["level"],
			"type":    generated["type"],
			"content": generated["content"],
		}, http.StatusConflict)
		if body["error"] != codeDuplicate {
			t.Fatalf("код ошибки: %v", body["error"])
		}
	})

	t.Run("поиск материала", func(t *testing.T) {
		body := s.do(t, http.MethodGet, "/api/materials?q=индЕКС&type=test", nil, http.StatusOK)
		items, ok := body["items"].([]any)
		if !ok || len(items) != 1 {
			t.Fatalf("найдено: %v", body["items"])
		}
		if body["total"] != float64(1) {
			t.Fatalf("всего: %v", body["total"])
		}
	})

	t.Run("просмотр материала", func(t *testing.T) {
		body := s.do(t, http.MethodGet, "/api/materials/1", nil, http.StatusOK)
		if body["topic"] != "Индексы в PostgreSQL" {
			t.Fatalf("тема: %v", body["topic"])
		}
	})

	t.Run("удаление материала", func(t *testing.T) {
		s.do(t, http.MethodDelete, "/api/materials/1", nil, http.StatusNoContent)
		s.do(t, http.MethodGet, "/api/materials/1", nil, http.StatusNotFound)
	})

	t.Run("выход", func(t *testing.T) {
		s.do(t, http.MethodPost, "/api/auth/logout", nil, http.StatusNoContent)
		s.do(t, http.MethodGet, "/api/auth/me", nil, http.StatusUnauthorized)
	})

	if materialID == 0 {
		t.Fatal("материал не сохранён")
	}
}

// TestRateLimit проверяет отказ 429 с временем до освобождения лимита.
func TestRateLimit(t *testing.T) {
	s := newTestServer(t, 1, llm.NewFake(llm.FakeModeOK))

	s.do(t, http.MethodPost, "/api/auth/register", map[string]any{
		"email":    "student@example.com",
		"password": "password123",
	}, http.StatusCreated)

	payload := map[string]any{
		"topic":          "Транзакции и ACID",
		"level":          "advanced",
		"type":           "test",
		"question_count": 5,
	}
	s.do(t, http.MethodPost, "/api/generate", payload, http.StatusOK)

	body := s.do(t, http.MethodPost, "/api/generate", payload, http.StatusTooManyRequests)
	if body["error"] != codeRateLimited {
		t.Fatalf("код ошибки: %v", body["error"])
	}
	retryAfter, ok := body["retry_after_min"].(float64)
	if !ok || retryAfter < 1 {
		t.Fatalf("время до освобождения лимита: %v", body["retry_after_min"])
	}
}

// TestGenerateInvalidStructure проверяет ответ 502, когда модель возвращает
// неверную структуру три раза подряд.
func TestGenerateInvalidStructure(t *testing.T) {
	s := newTestServer(t, 10, llm.NewFake(llm.FakeModeBroken))

	s.do(t, http.MethodPost, "/api/auth/register", map[string]any{
		"email":    "student@example.com",
		"password": "password123",
	}, http.StatusCreated)

	body := s.do(t, http.MethodPost, "/api/generate", map[string]any{
		"topic":          "Нормализация",
		"level":          "basic",
		"type":           "test",
		"question_count": 5,
	}, http.StatusBadGateway)
	if body["error"] != codeInvalidStructure {
		t.Fatalf("код ошибки: %v", body["error"])
	}
}

// TestGenerateTimeout проверяет ответ 504 при истёкшем ожидании модели.
func TestGenerateTimeout(t *testing.T) {
	s := newTestServer(t, 10, llm.NewFake(llm.FakeModeTimeout))

	s.do(t, http.MethodPost, "/api/auth/register", map[string]any{
		"email":    "student@example.com",
		"password": "password123",
	}, http.StatusCreated)

	body := s.do(t, http.MethodPost, "/api/generate", map[string]any{
		"topic":          "Нормализация",
		"level":          "basic",
		"type":           "test",
		"question_count": 5,
	}, http.StatusGatewayTimeout)
	if body["error"] != codeLLMTimeout {
		t.Fatalf("код ошибки: %v", body["error"])
	}
}

// TestUnknownRoute проверяет ответ 404 для неизвестного маршрута API.
func TestUnknownRoute(t *testing.T) {
	s := newTestServer(t, 10, llm.NewFake(llm.FakeModeOK))
	body := s.do(t, http.MethodGet, "/api/unknown", nil, http.StatusNotFound)
	if body["error"] != codeNotFound {
		t.Fatalf("код ошибки: %v", body["error"])
	}
}

// TestBindingError проверяет ответ 400 на неразбираемое тело запроса.
func TestBindingError(t *testing.T) {
	s := newTestServer(t, 10, llm.NewFake(llm.FakeModeOK))

	resp, err := s.client.Post(s.server.URL+"/api/auth/register", "application/json",
		bytes.NewBufferString(`{"email":`))
	if err != nil {
		t.Fatalf("запрос: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("код: %d", resp.StatusCode)
	}
}
