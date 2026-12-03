// Package llm содержит адаптер внешней языковой модели: интерфейс Provider,
// HTTP-реализацию для API, совместимого с OpenAI, и учебную заглушку
// FakeProvider для отладки без ключа и без расхода лимитов (подраздел 2.41).
package llm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"studyai/internal/domain"
)

// Prompt – готовый запрос к модели: системная инструкция, пользовательская
// часть и параметры, по которым он построен.
//
// Параметры нужны FakeProvider, чтобы вернуть осмысленный ответ, и журналу,
// чтобы связать обращение к модели с запросом пользователя.
type Prompt struct {
	System string
	User   string
	Params domain.GenerationParams
}

// Provider – единственная точка обращения к языковой модели. Сервис генерации
// зависит от этого интерфейса, а не от HTTP (NFR-08): в тестах и в
// демонстрационном режиме подставляется FakeProvider.
type Provider interface {
	// Complete отправляет запрос и возвращает сырой текст ответа модели.
	// Ошибки переводятся в доменные: ErrLLMTimeout, ErrLLMUnavailable,
	// ErrLLMRateLimited.
	Complete(ctx context.Context, prompt Prompt) (string, error)
}

// Options – настройки выбора реализации.
type Options struct {
	// Provider – openai или fake.
	Provider string
	// APIURL – адрес конечной точки chat/completions.
	APIURL string
	// APIKey – ключ поставщика.
	APIKey string
	// Model – имя модели.
	Model string
}

// New возвращает реализацию Provider по настройкам: OpenAIProvider для
// реального поставщика и FakeProvider для режима отладки.
func New(opts Options) (Provider, error) {
	switch opts.Provider {
	case "openai":
		if opts.APIKey == "" {
			return nil, errors.New("llm: не задан ключ API поставщика модели")
		}
		if opts.APIURL == "" {
			return nil, errors.New("llm: не задан адрес API поставщика модели")
		}
		return NewOpenAI(opts), nil
	case "fake", "":
		// Режим заглушки задаётся переменной LLM_FAKE_MODE (по умолчанию ok):
		// так можно воспроизвести сбой поставщика без ключа API.
		mode := strings.ToLower(strings.TrimSpace(os.Getenv("LLM_FAKE_MODE")))
		if mode == "" {
			return NewFake(FakeModeOK), nil
		}
		if !IsValidFakeMode(mode) {
			return nil, fmt.Errorf("llm: неизвестный режим заглушки LLM_FAKE_MODE=%q", mode)
		}
		return NewFake(FakeMode(mode)), nil
	case "openrouter":
		if opts.APIKey == "" {
			return nil, errors.New("llm: не задан ключ API OpenRouter")
		}
		if opts.APIURL == "" {
			opts.APIURL = "https://openrouter.ai/api/v1/chat/completions"
		}
		if opts.Model == "" {
			opts.Model = "openrouter/free" // или "mistralai/devstral-2512:free" и т.п.
		}
		return NewOpenAI(opts), nil

	case "groq":
		if opts.APIKey == "" {
			return nil, errors.New("llm: не задан ключ API Groq")
		}
		if opts.APIURL == "" {
			opts.APIURL = "https://api.groq.com/openai/v1/chat/completions"
		}
		if opts.Model == "" {
			opts.Model = "llama-3.1-8b-instant"
		}
		return NewOpenAI(opts), nil

	case "gemini":
		if opts.APIKey == "" {
			return nil, errors.New("llm: не задан ключ API Gemini")
		}
		if opts.APIURL == "" {
			opts.APIURL = "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
		}
		if opts.Model == "" {
			opts.Model = "gemini-2.0-flash"
		}
		return NewOpenAI(opts), nil
	default:
		return nil, fmt.Errorf("llm: неизвестный поставщик %q", opts.Provider)
	}
}
