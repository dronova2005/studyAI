package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

type Level string
type MaterialType string

const (
	LevelBasic        Level = "basic"
	LevelIntermediate Level = "intermediate"
	LevelAdvanced     Level = "advanced"

	TypeNotes MaterialType = "notes"
	TypeTest  MaterialType = "test"

	StatusSuccess = "success"
	StatusFailed  = "failed"
)

func (l Level) Valid() bool {
	switch l {
	case LevelBasic, LevelIntermediate, LevelAdvanced:
		return true
	}
	return false
}

func (t MaterialType) Valid() bool {
	return t == TypeNotes || t == TypeTest
}

type GenerationParams struct {
	Topic         string
	Level         Level
	Type          MaterialType
	QuestionCount int
}

// NewGenerationParams обрезает пробелы и валидирует.
func NewGenerationParams(topic string, level Level, typ MaterialType, count int) (GenerationParams, error) {
	p := GenerationParams{
		Topic:         strings.TrimSpace(topic),
		Level:         level,
		Type:          typ,
		QuestionCount: count,
	}
	if err := p.Validate(); err != nil {
		return GenerationParams{}, err
	}
	return p, nil
}

func (p GenerationParams) Validate() error {
	n := utf8.RuneCountInString(p.Topic)
	switch {
	case n == 0 || n > 200:
		return fmt.Errorf("%w: тема должна содержать от 1 до 200 символов", ErrValidation)
	case !p.Level.Valid():
		return fmt.Errorf("%w: недопустимый уровень", ErrValidation)
	case !p.Type.Valid():
		return fmt.Errorf("%w: недопустимый тип материала", ErrValidation)
	case p.Type == TypeTest && (p.QuestionCount < 5 || p.QuestionCount > 20):
		return fmt.Errorf("%w: число вопросов должно быть от 5 до 20", ErrValidation)
	case p.Type == TypeNotes && p.QuestionCount != 0:
		return fmt.Errorf("%w: для конспекта число вопросов должно быть 0", ErrValidation)
	}
	return nil
}

type Material struct {
	ID          int64           `json:"id"`
	UserID      int64           `json:"user_id"`
	Topic       string          `json:"topic"`
	Level       Level           `json:"level"`
	Type        MaterialType    `json:"type"`
	Content     json.RawMessage `json:"content"`
	ContentHash string          `json:"-"`
	CreatedAt   time.Time       `json:"created_at"`
}

// NewMaterial создаёт модель с нормализованным содержимым и SHA-256 хэшем.
func NewMaterial(userID int64, p GenerationParams, normalized json.RawMessage) (Material, error) {
	if len(normalized) == 0 {
		return Material{}, fmt.Errorf("%w: пустое содержимое", ErrValidation)
	}
	h := sha256.Sum256(normalized)
	return Material{
		UserID:      userID,
		Topic:       p.Topic,
		Level:       p.Level,
		Type:        p.Type,
		Content:     normalized,
		ContentHash: hex.EncodeToString(h[:]),
	}, nil
}

type GenerationRequest struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Status    string    `json:"status"`
	Attempts  int       `json:"attempts"`
	CreatedAt time.Time `json:"created_at"`
}
