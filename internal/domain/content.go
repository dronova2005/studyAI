package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Notes — конспект.
type Notes struct {
	Title    string    `json:"title"`
	Sections []Section `json:"sections"`
}

type Section struct {
	Heading string `json:"heading"`
	Text    string `json:"text"`
}

// Test — тест.
type Test struct {
	Title     string     `json:"title"`
	Questions []Question `json:"questions"`
}

type Question struct {
	Text    string    `json:"text"`
	Options [4]string `json:"options"`
	Correct int       `json:"correct"`
}

// Validate проверяет структуру Notes (FR-08).
func (n Notes) Validate() error {
	if strings.TrimSpace(n.Title) == "" {
		return fmt.Errorf("%w: заголовок конспекта пуст", ErrInvalidStructure)
	}
	if len(n.Sections) < 3 {
		return fmt.Errorf("%w: конспект должен содержать не менее 3 разделов", ErrInvalidStructure)
	}
	for i, s := range n.Sections {
		if strings.TrimSpace(s.Heading) == "" {
			return fmt.Errorf("%w: раздел %d: пустой заголовок", ErrInvalidStructure, i+1)
		}
		if strings.TrimSpace(s.Text) == "" {
			return fmt.Errorf("%w: раздел %d: пустой текст", ErrInvalidStructure, i+1)
		}
	}
	return nil
}

// Validate проверяет структуру Test. Если expected > 0 — точное совпадение,
// иначе допускается 5..20 (для сохранения без явного числа).
func (t Test) Validate(expected int) error {
	if strings.TrimSpace(t.Title) == "" {
		return fmt.Errorf("%w: заголовок теста пуст", ErrInvalidStructure)
	}
	n := len(t.Questions)
	if expected > 0 {
		if n != expected {
			return fmt.Errorf("%w: ожидалось %d вопросов, получено %d", ErrInvalidStructure, expected, n)
		}
	} else if n < 5 || n > 20 {
		return fmt.Errorf("%w: число вопросов должно быть от 5 до 20", ErrInvalidStructure)
	}
	for i, q := range t.Questions {
		if strings.TrimSpace(q.Text) == "" {
			return fmt.Errorf("%w: вопрос %d: пустой текст", ErrInvalidStructure, i+1)
		}
		for j, o := range q.Options {
			if strings.TrimSpace(o) == "" {
				return fmt.Errorf("%w: вопрос %d вариант %d: пусто", ErrInvalidStructure, i+1, j+1)
			}
		}
		if q.Correct < 0 || q.Correct > 3 {
			return fmt.Errorf("%w: вопрос %d: correct вне [0,3]", ErrInvalidStructure, i+1)
		}
	}
	return nil
}

// NormalizeMaterials — обёртка над валидатором, которая возвращает
// канонизированный JSON (порядок полей фиксирован структурой) — используется
// для вычисления content_hash.
func NormalizeMaterials(typ MaterialType, raw json.RawMessage, expectedQuestions int) (json.RawMessage, error) {
	switch typ {
	case TypeNotes:
		var n Notes
		if err := strictUnmarshal(raw, &n); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidStructure, err)
		}
		if err := n.Validate(); err != nil {
			return nil, err
		}
		return json.Marshal(n)
	case TypeTest:
		var t Test
		if err := strictUnmarshal(raw, &t); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidStructure, err)
		}
		if err := t.Validate(expectedQuestions); err != nil {
			return nil, err
		}
		return json.Marshal(t)
	default:
		return nil, fmt.Errorf("%w: неизвестный тип материала", ErrValidation)
	}
}
