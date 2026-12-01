package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// notesJSON собирает корректный JSON конспекта с заданным числом разделов.
func notesJSON(sections int) string {
	notes := Notes{Title: "Конспект"}
	for i := 0; i < sections; i++ {
		notes.Sections = append(notes.Sections, Section{
			Heading: fmt.Sprintf("Раздел %d", i+1),
			Text:    fmt.Sprintf("Текст раздела %d.", i+1),
		})
	}
	raw, _ := json.Marshal(notes)
	return string(raw)
}

// testJSON собирает корректный JSON теста с заданным числом вопросов.
func testJSON(questions int) string {
	test := Test{Title: "Тест"}
	for i := 0; i < questions; i++ {
		test.Questions = append(test.Questions, Question{
			Text:    fmt.Sprintf("Вопрос %d", i+1),
			Options: [4]string{"а", "б", "в", "г"},
			Correct: i % 4,
		})
	}
	raw, _ := json.Marshal(test)
	return string(raw)
}

// TestDecodeContentNotes проверяет разбор и проверку конспекта.
func TestDecodeContentNotes(t *testing.T) {
	t.Run("корректный конспект", func(t *testing.T) {
		canonical, err := DecodeContent(TypeNotes, []byte(notesJSON(3)))
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		var notes Notes
		if err := json.Unmarshal(canonical, &notes); err != nil {
			t.Fatalf("канонический JSON не разбирается: %v", err)
		}
		if len(notes.Sections) != 3 {
			t.Fatalf("разделов: %d", len(notes.Sections))
		}
	})

	t.Run("два раздела", func(t *testing.T) {
		_, err := DecodeContent(TypeNotes, []byte(notesJSON(2)))
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("пустой заголовок раздела", func(t *testing.T) {
		broken := `{"title":"К","sections":[{"heading":"","text":"т"},{"heading":"a","text":"b"},{"heading":"c","text":"d"}]}`
		if _, err := DecodeContent(TypeNotes, []byte(broken)); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("неизвестное поле", func(t *testing.T) {
		broken := `{"title":"К","sections":[{"heading":"a","text":"b"},{"heading":"c","text":"d"},{"heading":"e","text":"f"}],"extra":1}`
		if _, err := DecodeContent(TypeNotes, []byte(broken)); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("null вместо объекта", func(t *testing.T) {
		if _, err := DecodeContent(TypeNotes, []byte("null")); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("пустое содержимое", func(t *testing.T) {
		if _, err := DecodeContent(TypeNotes, nil); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("содержимое теста для конспекта", func(t *testing.T) {
		if _, err := DecodeContent(TypeNotes, []byte(testJSON(5))); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})
}

// TestDecodeContentTest проверяет разбор и проверку теста.
func TestDecodeContentTest(t *testing.T) {
	t.Run("корректный тест", func(t *testing.T) {
		canonical, err := DecodeContent(TypeTest, []byte(testJSON(5)))
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if got := QuestionCount(TypeTest, canonical); got != 5 {
			t.Fatalf("вопросов: %d", got)
		}
	})

	t.Run("три варианта ответа", func(t *testing.T) {
		broken := `{"title":"Т","questions":[{"text":"в","options":["а","б","в"],"correct":0}]}`
		if _, err := DecodeContent(TypeTest, []byte(broken)); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("пять вариантов ответа", func(t *testing.T) {
		broken := `{"title":"Т","questions":[{"text":"в","options":["а","б","в","г","д"],"correct":0}]}`
		if _, err := DecodeContent(TypeTest, []byte(broken)); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("пустой вариант ответа", func(t *testing.T) {
		broken := `{"title":"Т","questions":[{"text":"в","options":["а","","в","г"],"correct":0}]}`
		if _, err := DecodeContent(TypeTest, []byte(broken)); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("номер верного варианта вне диапазона", func(t *testing.T) {
		broken := `{"title":"Т","questions":[{"text":"в","options":["а","б","в","г"],"correct":4}]}`
		if _, err := DecodeContent(TypeTest, []byte(broken)); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})

	t.Run("тест без вопросов", func(t *testing.T) {
		broken := `{"title":"Т","questions":[]}`
		if _, err := DecodeContent(TypeTest, []byte(broken)); !errors.Is(err, ErrValidation) {
			t.Fatalf("ожидалась ошибка проверки, получено %v", err)
		}
	})
}

// TestContentHashNormalization проверяет исправление ошибки из таблицы 45:
// одинаковое содержимое с разными пробелами даёт одинаковый хэш.
func TestContentHashNormalization(t *testing.T) {
	compact := notesJSON(3)
	pretty := `{
		"title": "Конспект",
		"sections": [
			{"heading": "Раздел 1", "text": "Текст раздела 1."},
			{"heading": "Раздел 2", "text": "Текст раздела 2."},
			{"heading": "Раздел 3", "text": "Текст раздела 3."}
		]
	}`

	first, err := DecodeContent(TypeNotes, []byte(compact))
	if err != nil {
		t.Fatalf("разбор compact: %v", err)
	}
	second, err := DecodeContent(TypeNotes, []byte(pretty))
	if err != nil {
		t.Fatalf("разбор pretty: %v", err)
	}

	if ContentHash(first) != ContentHash(second) {
		t.Fatalf("хэши различаются:\n%s\n%s", ContentHash(first), ContentHash(second))
	}
	if len(ContentHash(first)) != 64 {
		t.Fatalf("длина хэша: %d, ожидалось 64", len(ContentHash(first)))
	}
}

// TestContentHashDiffers проверяет, что разное содержимое даёт разный хэш.
func TestContentHashDiffers(t *testing.T) {
	one, err := DecodeContent(TypeNotes, []byte(notesJSON(3)))
	if err != nil {
		t.Fatalf("разбор: %v", err)
	}
	other, err := DecodeContent(TypeNotes, []byte(strings.Replace(notesJSON(3), "Конспект", "Конспект 2", 1)))
	if err != nil {
		t.Fatalf("разбор: %v", err)
	}
	if ContentHash(one) == ContentHash(other) {
		t.Fatal("хэши одинаковы для разного содержимого")
	}
}

// TestNewMaterial проверяет, что материал создаётся с владельцем, темой и
// вычисленным хэшем, а недопустимые данные отклоняются.
func TestNewMaterial(t *testing.T) {
	params := GenerationParams{Topic: "  Нормализация  ", Level: LevelBasic, Type: TypeNotes}
	material, err := NewMaterial(7, params, json.RawMessage(notesJSON(3)))
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if material.UserID != 7 {
		t.Fatalf("владелец: %d", material.UserID)
	}
	if material.Topic != "Нормализация" {
		t.Fatalf("тема не нормализована: %q", material.Topic)
	}
	if len(material.ContentHash) != 64 {
		t.Fatalf("хэш: %q", material.ContentHash)
	}
	if !material.CreatedAt.IsZero() {
		t.Fatal("дата создания должна заполняться СУБД, а не конструктором")
	}

	if _, err := NewMaterial(0, params, json.RawMessage(notesJSON(3))); !errors.Is(err, ErrValidation) {
		t.Fatalf("ожидалась ошибка для пользователя 0, получено %v", err)
	}
}

// TestQuestionCountForNotes проверяет, что у конспекта число вопросов равно 0.
func TestQuestionCountForNotes(t *testing.T) {
	canonical, err := DecodeContent(TypeNotes, []byte(notesJSON(3)))
	if err != nil {
		t.Fatalf("разбор: %v", err)
	}
	if got := QuestionCount(TypeNotes, canonical); got != 0 {
		t.Fatalf("вопросов у конспекта: %d", got)
	}
}
