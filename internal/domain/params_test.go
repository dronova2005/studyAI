package domain

import (
	"errors"
	"strings"
	"testing"
)

// validationField возвращает имя поля из ошибки проверки.
func validationField(t *testing.T, err error) string {
	t.Helper()
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("ожидалась ошибка проверки поля, получено %v", err)
	}
	return validationErr.Field
}

// TestGenerationParamsValidate проверяет правила таблицы 37, включая граничные
// значения длины темы (в символах, а не в байтах) и числа вопросов.
func TestGenerationParamsValidate(t *testing.T) {
	const validTopic = "Индексы в PostgreSQL"

	tests := []struct {
		name      string
		topic     string
		level     Level
		typ       MaterialType
		count     int
		wantField string
	}{
		{name: "пустая тема", topic: "", level: LevelBasic, typ: TypeNotes, wantField: "topic"},
		{name: "тема из пробелов", topic: "   ", level: LevelBasic, typ: TypeNotes, wantField: "topic"},
		{name: "тема из одного символа", topic: "я", level: LevelBasic, typ: TypeNotes},
		{name: "тема из 200 символов", topic: strings.Repeat("я", 200), level: LevelBasic, typ: TypeNotes},
		{name: "тема из 200 символов латиницы", topic: strings.Repeat("a", 200), level: LevelBasic, typ: TypeNotes},
		{name: "тема из 201 символа", topic: strings.Repeat("я", 201), level: LevelBasic, typ: TypeNotes, wantField: "topic"},
		{
			name:  "тема из 120 русских букв не считается длинной",
			topic: strings.Repeat("я", 120), level: LevelIntermediate, typ: TypeNotes,
		},
		{name: "недопустимый уровень", topic: validTopic, level: Level("expert"), typ: TypeNotes, wantField: "level"},
		{name: "недопустимый тип", topic: validTopic, level: LevelBasic, typ: MaterialType("quiz"), wantField: "type"},
		{name: "четыре вопроса", topic: validTopic, level: LevelBasic, typ: TypeTest, count: 4, wantField: "question_count"},
		{name: "пять вопросов", topic: validTopic, level: LevelBasic, typ: TypeTest, count: 5},
		{name: "двадцать вопросов", topic: validTopic, level: LevelAdvanced, typ: TypeTest, count: 20},
		{name: "двадцать один вопрос", topic: validTopic, level: LevelBasic, typ: TypeTest, count: 21, wantField: "question_count"},
		{name: "конспект с числом вопросов", topic: validTopic, level: LevelBasic, typ: TypeNotes, count: 5, wantField: "question_count"},
		{name: "конспект без вопросов", topic: validTopic, level: LevelAdvanced, typ: TypeNotes, count: 0},
		{name: "тест без числа вопросов", topic: validTopic, level: LevelBasic, typ: TypeTest, count: 0, wantField: "question_count"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			params := GenerationParams{
				Topic:         test.topic,
				Level:         test.level,
				Type:          test.typ,
				QuestionCount: test.count,
			}
			err := params.Validate()
			if test.wantField == "" {
				if err != nil {
					t.Fatalf("ожидался успех, получена ошибка: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("ожидалась ошибка по полю %q", test.wantField)
			}
			if !errors.Is(err, ErrValidation) {
				t.Fatalf("ошибка должна оборачивать ErrValidation, получено %v", err)
			}
			if got := validationField(t, err); got != test.wantField {
				t.Fatalf("поле ошибки: получено %q, ожидалось %q", got, test.wantField)
			}
		})
	}
}

// TestNewGenerationParams проверяет, что конструктор удаляет пробелы по краям
// темы и не пропускает недопустимые параметры.
func TestNewGenerationParams(t *testing.T) {
	params, err := NewGenerationParams("  Транзакции и ACID  ", LevelAdvanced, TypeTest, 5)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if params.Topic != "Транзакции и ACID" {
		t.Fatalf("тема не нормализована: %q", params.Topic)
	}

	if _, err := NewGenerationParams("", LevelBasic, TypeNotes, 0); err == nil {
		t.Fatal("ожидалась ошибка для пустой темы")
	}
}

// TestLevelAndTypeTitles проверяет русские названия: они попадают в промпт и
// в сообщения об ошибках.
func TestLevelAndTypeTitles(t *testing.T) {
	if got := LevelBasic.Title(); got != "базовый" {
		t.Fatalf("LevelBasic.Title(): %q", got)
	}
	if got := LevelIntermediate.Title(); got != "средний" {
		t.Fatalf("LevelIntermediate.Title(): %q", got)
	}
	if got := LevelAdvanced.Title(); got != "продвинутый" {
		t.Fatalf("LevelAdvanced.Title(): %q", got)
	}
	if got := TypeNotes.Title(); got != "конспект" {
		t.Fatalf("TypeNotes.Title(): %q", got)
	}
	if got := TypeTest.Title(); got != "тест" {
		t.Fatalf("TypeTest.Title(): %q", got)
	}
}

// TestParseHelpers проверяет разбор значений из строк запроса: регистр и
// пробелы не должны влиять на результат.
func TestParseHelpers(t *testing.T) {
	if got := ParseLevel("  ADVANCED "); got != LevelAdvanced {
		t.Fatalf("ParseLevel: %q", got)
	}
	if got := ParseMaterialType("Test"); got != TypeTest {
		t.Fatalf("ParseMaterialType: %q", got)
	}
}
