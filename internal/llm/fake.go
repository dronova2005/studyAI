package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"studyai/internal/domain"
)

// FakeMode – режим учебной заглушки. Режимы отличаются поведением и позволяют
// проверить ветки обработки ошибок без ключа API и без расхода лимитов
// поставщика (NFR-08, таблица 44).
type FakeMode string

// Режимы FakeProvider.
const (
	// FakeModeOK – корректный ответ требуемой структуры.
	FakeModeOK FakeMode = "ok"
	// FakeModeBroken – обрывок JSON: проверяет повтор запроса по FR-08.
	FakeModeBroken FakeMode = "broken"
	// FakeModeNull – литерал null: проверяет защиту от пустого ответа.
	FakeModeNull FakeMode = "null"
	// FakeModeWrongCount – число вопросов не совпадает с запрошенным.
	FakeModeWrongCount FakeMode = "wrong_count"
	// FakeModeTimeout – ожидание до отмены контекста: проверяет 504.
	FakeModeTimeout FakeMode = "timeout"
	// FakeModeError – поставщик недоступен: проверяет 503.
	FakeModeError FakeMode = "error"
	// FakeModeRateLimited – поставщик вернул 429.
	FakeModeRateLimited FakeMode = "rate_limited"
)

// FakeProvider – реализация Provider, возвращающая подготовленный JSON.
// Включается настройкой LLM_PROVIDER=fake.
type FakeProvider struct {
	mode FakeMode
}

// NewFake создаёт заглушку в заданном режиме.
func NewFake(mode FakeMode) *FakeProvider {
	return &FakeProvider{mode: mode}
}

// Mode возвращает текущий режим – используется в журнале при запуске.
func (f *FakeProvider) Mode() FakeMode { return f.mode }

// Complete возвращает ответ согласно режиму.
func (f *FakeProvider) Complete(ctx context.Context, prompt Prompt) (string, error) {
	switch f.mode {
	case FakeModeTimeout:
		// Ждём отмены контекста: так же ведёт себя реальный запрос, который
		// не получил ответа за отведённое время.
		<-ctx.Done()
		return "", fmt.Errorf("%w: %v", domain.ErrLLMTimeout, ctx.Err())
	case FakeModeError:
		return "", fmt.Errorf("%w: учебный сбой поставщика", domain.ErrLLMUnavailable)
	case FakeModeRateLimited:
		return "", fmt.Errorf("%w: учебный ответ 429", domain.ErrLLMRateLimited)
	case FakeModeNull:
		return "null", nil
	case FakeModeBroken:
		return `{"title": "Конспект", "sections": [`, nil
	case FakeModeWrongCount:
		return f.buildTest(prompt.Params, prompt.Params.QuestionCount+1), nil
	case FakeModeOK, "":
		if prompt.Params.Type == domain.TypeTest {
			return f.buildTest(prompt.Params, prompt.Params.QuestionCount), nil
		}
		return f.buildNotes(prompt.Params), nil
	default:
		return "", fmt.Errorf("%w: неизвестный режим заглушки %q", domain.ErrLLMUnavailable, f.mode)
	}
}

// buildNotes собирает конспект из трёх разделов – минимально допустимого
// числа по таблице 37.
func (f *FakeProvider) buildNotes(params domain.GenerationParams) string {
	notes := domain.Notes{
		Title: "Конспект: " + params.Topic,
		Sections: []domain.Section{
			{
				Heading: "Основные понятия",
				Text: fmt.Sprintf("Раздел 1 конспекта по теме «%s» для уровня «%s». Определения ключевых терминов.",
					params.Topic, params.Level.Title()),
			},
			{
				Heading: "Как это работает",
				Text:    "Раздел 2: механизм работы, последовательность шагов и типичный пример применения.",
			},
			{
				Heading: "Практические рекомендации",
				Text:    "Раздел 3: типичные ошибки, способы проверки результата и краткое резюме.",
			},
		},
	}
	return mustJSON(notes)
}

// buildTest собирает тест с указанным числом вопросов и четырьмя вариантами.
func (f *FakeProvider) buildTest(params domain.GenerationParams, count int) string {
	if count <= 0 {
		count = 1
	}
	questions := make([]domain.Question, 0, count)
	for i := 0; i < count; i++ {
		questions = append(questions, domain.Question{
			Text: fmt.Sprintf("Вопрос %d. Что верно для темы «%s» (уровень «%s»)?",
				i+1, params.Topic, params.Level.Title()),
			Options: [4]string{
				"Верное утверждение",
				"Неверное утверждение",
				"Утверждение, верное только частично",
				"Утверждение, не относящееся к теме",
			},
			Correct: i % 4,
		})
	}
	return mustJSON(domain.Test{
		Title:     "Тест: " + params.Topic,
		Questions: questions,
	})
}

// mustJSON сериализует подготовленную структуру; ошибка невозможна, так как
// структуры состоят только из строк и чисел.
func mustJSON(value any) string {
	out, err := json.Marshal(value)
	if err != nil {
		return `{"title": "ошибка заглушки"}`
	}
	return string(out)
}

// IsValidFakeMode сообщает, известен ли режим. Используется при проверке
// настройки LLM_FAKE_MODE, чтобы опечатка не приводила к молчаливому сбою.
func IsValidFakeMode(mode string) bool {
	switch FakeMode(strings.ToLower(strings.TrimSpace(mode))) {
	case FakeModeOK, FakeModeBroken, FakeModeNull, FakeModeWrongCount,
		FakeModeTimeout, FakeModeError, FakeModeRateLimited:
		return true
	default:
		return false
	}
}
