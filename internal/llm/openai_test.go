package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"studyai/internal/domain"
)

// params – параметры запроса для тестов.
func params(kind domain.MaterialType, questions int) domain.GenerationParams {
	return domain.GenerationParams{
		Topic:         "Индексы в PostgreSQL",
		Level:         domain.LevelIntermediate,
		Type:          kind,
		QuestionCount: questions,
	}
}

// TestFakeProviderOK проверяет, что заглушка возвращает ответ требуемой
// структуры: его принимает валидатор без повторов.
func TestFakeProviderOK(t *testing.T) {
	provider := NewFake(FakeModeOK)

	raw, err := provider.Complete(context.Background(), Prompt{Params: params(domain.TypeTest, 5)})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	canonical, err := domain.DecodeContent(domain.TypeTest, []byte(raw))
	if err != nil {
		t.Fatalf("ответ заглушки не проходит проверку: %v", err)
	}
	if got := domain.QuestionCount(domain.TypeTest, canonical); got != 5 {
		t.Fatalf("вопросов: %d", got)
	}

	raw, err = provider.Complete(context.Background(), Prompt{Params: params(domain.TypeNotes, 0)})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if _, err := domain.DecodeContent(domain.TypeNotes, []byte(raw)); err != nil {
		t.Fatalf("конспект заглушки не проходит проверку: %v", err)
	}
}

// TestFakeProviderModes проверяет режимы сбоев: они нужны для отладки ветвей
// обработки ошибок без ключа API (таблица 44).
func TestFakeProviderModes(t *testing.T) {
	tests := []struct {
		mode    FakeMode
		wantErr error
	}{
		{mode: FakeModeError, wantErr: domain.ErrLLMUnavailable},
		{mode: FakeModeRateLimited, wantErr: domain.ErrLLMRateLimited},
	}

	for _, test := range tests {
		t.Run(string(test.mode), func(t *testing.T) {
			_, err := NewFake(test.mode).Complete(context.Background(), Prompt{Params: params(domain.TypeTest, 5)})
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("ожидалась %v, получено %v", test.wantErr, err)
			}
		})
	}

	t.Run("timeout", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		_, err := NewFake(FakeModeTimeout).Complete(ctx, Prompt{Params: params(domain.TypeTest, 5)})
		if !errors.Is(err, domain.ErrLLMTimeout) {
			t.Fatalf("ожидалась ErrLLMTimeout, получено %v", err)
		}
	})

	t.Run("null", func(t *testing.T) {
		raw, err := NewFake(FakeModeNull).Complete(context.Background(), Prompt{Params: params(domain.TypeTest, 5)})
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if strings.TrimSpace(raw) != "null" {
			t.Fatalf("ответ: %q", raw)
		}
	})

	t.Run("wrong_count", func(t *testing.T) {
		raw, err := NewFake(FakeModeWrongCount).Complete(context.Background(), Prompt{Params: params(domain.TypeTest, 5)})
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		canonical, err := domain.DecodeContent(domain.TypeTest, []byte(raw))
		if err != nil {
			t.Fatalf("структура ответа некорректна: %v", err)
		}
		if got := domain.QuestionCount(domain.TypeTest, canonical); got != 6 {
			t.Fatalf("вопросов: %d, ожидалось 6", got)
		}
	})
}

// TestIsValidFakeMode проверяет проверку настройки LLM_FAKE_MODE.
func TestIsValidFakeMode(t *testing.T) {
	for _, mode := range []string{"ok", "broken", "null", "wrong_count", "timeout", "error", "rate_limited", " OK "} {
		if !IsValidFakeMode(mode) {
			t.Fatalf("режим %q должен быть допустим", mode)
		}
	}
	if IsValidFakeMode("экспериментальный") {
		t.Fatal("неизвестный режим признан допустимым")
	}
}

// TestOpenAIProviderSuccess проверяет разбор успешного ответа поставщика.
func TestOpenAIProviderSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("ключ не передан: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("неверный Content-Type: %q", r.Header.Get("Content-Type"))
		}

		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("тело запроса: %v", err)
		}
		if body.Model != "gpt-4o-mini" {
			t.Errorf("модель: %q", body.Model)
		}
		if len(body.Messages) != 2 || body.Messages[0].Role != "system" || body.Messages[1].Role != "user" {
			t.Errorf("сообщения: %+v", body.Messages)
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"  {\"title\":\"Т\"}  "}}]}`)
	}))
	defer server.Close()

	provider := NewOpenAI(Options{APIURL: server.URL, APIKey: "test-key", Model: "gpt-4o-mini"})
	raw, err := provider.Complete(context.Background(), Prompt{System: "system", User: "user", Params: params(domain.TypeNotes, 0)})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if raw != `{"title":"Т"}` {
		t.Fatalf("ответ не обрезан по краям: %q", raw)
	}
}

// TestOpenAIProviderStatusCodes проверяет перевод кодов поставщика в доменные
// ошибки (таблица 42).
func TestOpenAIProviderStatusCodes(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr error
	}{
		{name: "429", status: http.StatusTooManyRequests, body: `{"error":{"message":"rate"}}`, wantErr: domain.ErrLLMRateLimited},
		{name: "500", status: http.StatusInternalServerError, body: `{"error":{"message":"boom"}}`, wantErr: domain.ErrLLMUnavailable},
		{name: "401", status: http.StatusUnauthorized, body: `{"error":{"message":"key"}}`, wantErr: domain.ErrLLMUnavailable},
		{name: "400", status: http.StatusBadRequest, body: `{"error":{"message":"bad"}}`, wantErr: domain.ErrLLMUnavailable},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				fmt.Fprint(w, test.body)
			}))
			defer server.Close()

			provider := NewOpenAI(Options{APIURL: server.URL, APIKey: "test-key", Model: "m"})
			_, err := provider.Complete(context.Background(), Prompt{})
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("ожидалась %v, получено %v", test.wantErr, err)
			}
		})
	}
}

// TestOpenAIProviderEmptyResponse проверяет отказ при пустом ответе модели.
func TestOpenAIProviderEmptyResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"choices":[]}`)
	}))
	defer server.Close()

	provider := NewOpenAI(Options{APIURL: server.URL, APIKey: "test-key", Model: "m"})
	if _, err := provider.Complete(context.Background(), Prompt{}); !errors.Is(err, domain.ErrLLMUnavailable) {
		t.Fatalf("ожидалась ErrLLMUnavailable, получено %v", err)
	}
}

// TestOpenAIProviderTimeout проверяет перевод истёкшего срока в ErrLLMTimeout.
func TestOpenAIProviderTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer server.Close()

	provider := NewOpenAI(Options{APIURL: server.URL, APIKey: "test-key", Model: "m"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()

	if _, err := provider.Complete(ctx, Prompt{}); !errors.Is(err, domain.ErrLLMTimeout) {
		t.Fatalf("ожидалась ErrLLMTimeout, получено %v", err)
	}
}

// TestNewProviderFactory проверяет выбор реализации по настройке.
func TestNewProviderFactory(t *testing.T) {
	if _, err := New(Options{Provider: "fake"}); err != nil {
		t.Fatalf("режим fake: %v", err)
	}
	if _, err := New(Options{Provider: "openai"}); err == nil {
		t.Fatal("без ключа API реальный поставщик не должен создаваться")
	}
	if _, err := New(Options{Provider: "openai", APIKey: "key", APIURL: "http://localhost"}); err != nil {
		t.Fatalf("реальный поставщик с ключом: %v", err)
	}
	if _, err := New(Options{Provider: "unknown"}); err == nil {
		t.Fatal("неизвестный поставщик должен отклоняться")
	}
}
