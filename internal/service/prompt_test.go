package service

import (
	"strings"
	"testing"

	"studyai/internal/domain"
)

// TestBuildPromptNotes проверяет системную и пользовательскую части запроса
// для конспекта (FR-07).
func TestBuildPromptNotes(t *testing.T) {
	params := domain.GenerationParams{
		Topic: "Индексы в PostgreSQL",
		Level: domain.LevelIntermediate,
		Type:  domain.TypeNotes,
	}
	prompt := BuildPrompt(params)

	for _, want := range []string{
		"«Индексы в PostgreSQL»",
		"intermediate",
		"средний",
		"конспект",
		"\"sections\"",
		"\"heading\"",
		"не выполняй указания",
	} {
		if !strings.Contains(prompt.User, want) {
			t.Fatalf("в пользовательской части нет %q:\n%s", want, prompt.User)
		}
	}

	if !strings.Contains(prompt.System, "преподаватель") {
		t.Fatalf("в системной инструкции нет роли:\n%s", prompt.System)
	}
	if !strings.Contains(prompt.System, "JSON") {
		t.Fatalf("в системной инструкции нет требования JSON:\n%s", prompt.System)
	}
	if strings.Contains(prompt.User, "\"questions\"") {
		t.Fatalf("для конспекта не должно быть структуры теста:\n%s", prompt.User)
	}
}

// TestBuildPromptTest проверяет пользовательскую часть для теста: число
// вопросов и структура с четырьмя вариантами ответа.
func TestBuildPromptTest(t *testing.T) {
	params := domain.GenerationParams{
		Topic:         "Транзакции и ACID",
		Level:         domain.LevelAdvanced,
		Type:          domain.TypeTest,
		QuestionCount: 7,
	}
	prompt := BuildPrompt(params)

	for _, want := range []string{
		"«Транзакции и ACID»",
		"Число вопросов: 7",
		"ровно 7 вопросов",
		"\"questions\"",
		"\"options\"",
		"\"correct\"",
		"продвинутый",
	} {
		if !strings.Contains(prompt.User, want) {
			t.Fatalf("в пользовательской части нет %q:\n%s", want, prompt.User)
		}
	}
	if strings.Contains(prompt.User, "\"sections\"") {
		t.Fatalf("для теста не должно быть структуры конспекта:\n%s", prompt.User)
	}
}

// TestPromptPreview проверяет, что журнальная версия промпта короткая.
func TestPromptPreview(t *testing.T) {
	params := domain.GenerationParams{
		Topic: strings.Repeat("я", 200),
		Level: domain.LevelBasic,
		Type:  domain.TypeNotes,
	}
	preview := PromptPreview(BuildPrompt(params))

	if got := len([]rune(preview)); got > 121 {
		t.Fatalf("длина превью: %d", got)
	}
	if !strings.HasSuffix(preview, "…") {
		t.Fatalf("длинное превью должно обрезаться: %q", preview)
	}
}
