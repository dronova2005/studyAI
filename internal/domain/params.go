package domain

import (
	"strings"
	"unicode/utf8"
)

// Ограничения предметной области (таблица 37).
const (
	// MaxTopicLength – максимальная длина темы в символах, а не в байтах.
	MaxTopicLength = 200

	// MinQuestionCount и MaxQuestionCount ограничивают число вопросов теста.
	MinQuestionCount = 5
	MaxQuestionCount = 20
)

// Level – уровень подготовки материала (FR-04).
type Level string

// Допустимые уровни.
const (
	LevelBasic        Level = "basic"
	LevelIntermediate Level = "intermediate"
	LevelAdvanced     Level = "advanced"
)

// Valid сообщает, входит ли уровень в перечень допустимых значений.
func (l Level) Valid() bool {
	switch l {
	case LevelBasic, LevelIntermediate, LevelAdvanced:
		return true
	default:
		return false
	}
}

// Title возвращает русское название уровня для интерфейса и промпта.
func (l Level) Title() string {
	switch l {
	case LevelBasic:
		return "базовый"
	case LevelIntermediate:
		return "средний"
	case LevelAdvanced:
		return "продвинутый"
	default:
		return string(l)
	}
}

// ParseLevel разбирает уровень из строки запроса.
func ParseLevel(s string) Level { return Level(strings.TrimSpace(strings.ToLower(s))) }

// MaterialType – тип материала (FR-05): конспект или тест.
type MaterialType string

// Допустимые типы материалов.
const (
	TypeNotes MaterialType = "notes"
	TypeTest  MaterialType = "test"
)

// Valid сообщает, входит ли тип в перечень допустимых значений.
func (t MaterialType) Valid() bool {
	switch t {
	case TypeNotes, TypeTest:
		return true
	default:
		return false
	}
}

// Title возвращает русское название типа материала.
func (t MaterialType) Title() string {
	switch t {
	case TypeNotes:
		return "конспект"
	case TypeTest:
		return "тест"
	default:
		return string(t)
	}
}

// ParseMaterialType разбирает тип материала из строки запроса.
func ParseMaterialType(s string) MaterialType {
	return MaterialType(strings.TrimSpace(strings.ToLower(s)))
}

// GenerationParams – параметры генерации материала (FR-03 – FR-06).
//
// В JSON теги отсутствуют намеренно: разбором HTTP-запросов занимается
// пакет httpapi (dto.go), модели остаются независимыми от транспорта.
type GenerationParams struct {
	Topic         string
	Level         Level
	Type          MaterialType
	QuestionCount int
}

// NewGenerationParams удаляет пробелы по краям темы и проверяет параметры.
func NewGenerationParams(topic string, level Level, materialType MaterialType, questionCount int) (GenerationParams, error) {
	p := GenerationParams{
		Topic:         strings.TrimSpace(topic),
		Level:         level,
		Type:          materialType,
		QuestionCount: questionCount,
	}
	if err := p.Validate(); err != nil {
		return GenerationParams{}, err
	}
	return p, nil
}

// Validate проверяет все правила таблицы 37. Длина темы считается в символах
// (utf8.RuneCountInString), поэтому 120 русских букв не считаются слишком
// длинной темой – это исправление ошибки из таблицы 45.
func (p GenerationParams) Validate() error {
	if err := p.ValidateMeta(); err != nil {
		return err
	}
	switch {
	case p.Type == TypeTest && (p.QuestionCount < MinQuestionCount || p.QuestionCount > MaxQuestionCount):
		return Invalid("question_count",
			"число вопросов должно быть от 5 до 20")
	case p.Type == TypeNotes && p.QuestionCount != 0:
		return Invalid("question_count",
			"для конспекта число вопросов должно быть равно 0")
	}
	return nil
}

// ValidateMeta проверяет только тему, уровень и тип – без числа вопросов.
// Используется при сохранении готового материала, где число вопросов
// вычисляется из самого содержимого.
func (p GenerationParams) ValidateMeta() error {
	switch n := utf8.RuneCountInString(strings.TrimSpace(p.Topic)); {
	case n == 0 || n > MaxTopicLength:
		return Invalid("topic", "тема должна содержать от 1 до 200 символов")
	case !p.Level.Valid():
		return Invalid("level", "недопустимый уровень: ожидается basic, intermediate или advanced")
	case !p.Type.Valid():
		return Invalid("type", "недопустимый тип материала: ожидается notes или test")
	}
	return nil
}
