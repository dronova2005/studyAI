package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"studyai/internal/domain"
)

// validNotesJSON собирает корректный JSON конспекта из трёх разделов.
func validNotesJSON() string {
	notes := domain.Notes{Title: "Конспект"}
	for i := 0; i < 3; i++ {
		notes.Sections = append(notes.Sections, domain.Section{
			Heading: fmt.Sprintf("Раздел %d", i+1),
			Text:    fmt.Sprintf("Текст %d.", i+1),
		})
	}
	raw, _ := json.Marshal(notes)
	return string(raw)
}

// validTestJSON собирает корректный JSON теста на заданное число вопросов.
func validTestJSON(questions int) string {
	test := domain.Test{Title: "Тест"}
	for i := 0; i < questions; i++ {
		test.Questions = append(test.Questions, domain.Question{
			Text:    fmt.Sprintf("Вопрос %d", i+1),
			Options: [4]string{"а", "б", "в", "г"},
			Correct: i % 4,
		})
	}
	raw, _ := json.Marshal(test)
	return string(raw)
}

// notesParams – параметры генерации конспекта.
func notesParams() domain.GenerationParams {
	return domain.GenerationParams{Topic: "Тема", Level: domain.LevelBasic, Type: domain.TypeNotes}
}

// testParams – параметры генерации теста.
func testParams(questions int) domain.GenerationParams {
	return domain.GenerationParams{
		Topic: "Тема", Level: domain.LevelBasic, Type: domain.TypeTest, QuestionCount: questions,
	}
}

// TestValidateContentNotes проверяет разбор ответа модели для конспекта.
func TestValidateContentNotes(t *testing.T) {
	t.Run("корректный ответ", func(t *testing.T) {
		content, err := ValidateContent(notesParams(), validNotesJSON())
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if content.Type != domain.TypeNotes {
			t.Fatalf("тип: %q", content.Type)
		}
		var notes domain.Notes
		if err := json.Unmarshal(content.JSON, &notes); err != nil {
			t.Fatalf("содержимое не разбирается: %v", err)
		}
		if len(notes.Sections) != 3 {
			t.Fatalf("разделов: %d", len(notes.Sections))
		}
	})

	t.Run("обёртка ```json", func(t *testing.T) {
		raw := "```json\n" + validNotesJSON() + "\n```"
		if _, err := ValidateContent(notesParams(), raw); err != nil {
			t.Fatalf("обёртка должна удаляться: %v", err)
		}
	})

	t.Run("пояснение до и после объекта", func(t *testing.T) {
		raw := "Вот конспект:\n" + validNotesJSON() + "\nНадеюсь, подойдёт."
		if _, err := ValidateContent(notesParams(), raw); err != nil {
			t.Fatalf("текст вокруг объекта должен отбрасываться: %v", err)
		}
	})

	t.Run("два раздела", func(t *testing.T) {
		raw := `{"title":"К","sections":[{"heading":"a","text":"b"},{"heading":"c","text":"d"}]}`
		_, err := ValidateContent(notesParams(), raw)
		if !errors.Is(err, domain.ErrInvalidStructure) {
			t.Fatalf("ожидалась неверная структура, получено %v", err)
		}
	})
}

// TestValidateContentTest проверяет разбор ответа модели для теста.
func TestValidateContentTest(t *testing.T) {
	t.Run("корректный ответ", func(t *testing.T) {
		content, err := ValidateContent(testParams(5), validTestJSON(5))
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if got := domain.QuestionCount(domain.TypeTest, content.JSON); got != 5 {
			t.Fatalf("вопросов: %d", got)
		}
	})

	t.Run("шесть вопросов вместо пяти", func(t *testing.T) {
		_, err := ValidateContent(testParams(5), validTestJSON(6))
		if !errors.Is(err, domain.ErrInvalidStructure) {
			t.Fatalf("ожидалась неверная структура, получено %v", err)
		}
	})

	t.Run("неизвестное поле", func(t *testing.T) {
		raw := `{"title":"Т","questions":[{"text":"в","options":["а","б","в","г"],"correct":0,"hint":"x"}]}`
		_, err := ValidateContent(testParams(1), raw)
		if !errors.Is(err, domain.ErrInvalidStructure) {
			t.Fatalf("ожидалась неверная структура, получено %v", err)
		}
	})
}

// TestValidateContentErrors проверяет отказы на пустой и неверный ответ.
func TestValidateContentErrors(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "пустой ответ", raw: ""},
		{name: "только пробелы", raw: "   \n\t "},
		{name: "литерал null", raw: "null"},
		{name: "обрывок JSON", raw: `{"title": "Конспект", "sections": [`},
		{name: "не JSON", raw: "Извините, я не могу помочь."},
		{name: "JSON-массив", raw: `[{"title":"К"}]`},
		{name: "закрывающая скобка раньше открывающей", raw: `} {`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ValidateContent(notesParams(), test.raw)
			if err == nil {
				t.Fatal("ожидалась ошибка")
			}
			if !errors.Is(err, domain.ErrInvalidStructure) {
				t.Fatalf("ошибка должна оборачивать ErrInvalidStructure: %v", err)
			}
		})
	}
}

// TestExtractJSON проверяет выделение объекта из текста.
func TestExtractJSON(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "объект без обёртки", in: `{"a":1}`, want: `{"a":1}`},
		{name: "обёртка json", in: "```json\n{\"a\":1}\n```", want: `{"a":1}`},
		{name: "обёртка без языка", in: "```\n{\"a\":1}\n```", want: `{"a":1}`},
		{name: "текст вокруг", in: `ответ: {"a":1} конец`, want: `{"a":1}`},
		{name: "вложенные скобки", in: `{"a":{"b":2}}`, want: `{"a":{"b":2}}`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := extractJSON(test.in)
			if err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			if got != test.want {
				t.Fatalf("получено %q, ожидалось %q", got, test.want)
			}
		})
	}
}

// TestExtractJSONErrors проверяет отказы на тексте без объекта.
func TestExtractJSONErrors(t *testing.T) {
	for _, raw := range []string{"", "просто текст", "{", "}"} {
		if _, err := extractJSON(raw); err == nil {
			t.Fatalf("ожидалась ошибка для %q", raw)
		}
	}
}

// TestStripCodeFence проверяет удаление обёртки из обратных кавычек.
func TestStripCodeFence(t *testing.T) {
	if got := stripCodeFence("```JSON\n{}\n```"); got != "{}" {
		t.Fatalf("получено %q", got)
	}
	if got := stripCodeFence("{}"); got != "{}" {
		t.Fatalf("текст без обёртки изменён: %q", got)
	}
	// Обёртка с неожиданным языком остаётся: extractJSON всё равно найдёт
	// объект по скобкам, поэтому данные не теряются.
	if got := stripCodeFence("```text\n{}\n```"); !strings.Contains(got, "{}") {
		t.Fatalf("потерян объект: %q", got)
	}
}
