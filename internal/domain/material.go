package domain

import (
	"encoding/json"
	"strings"
	"time"
)

// Material – сохранённый материал пользователя (таблица 37).
//
// Поле UserID никогда не берётся из тела запроса: сервис подставляет значение
// из токена, поэтому подменить владельца нельзя (NFR-05).
type Material struct {
	ID          int64           `json:"id"`
	UserID      int64           `json:"-"`
	Topic       string          `json:"topic"`
	Level       Level           `json:"level"`
	Type        MaterialType    `json:"type"`
	Content     json.RawMessage `json:"content"`
	ContentHash string          `json:"-"`
	CreatedAt   time.Time       `json:"created_at"`
}

// NewMaterial создаёт материал с проверкой параметров и содержимого,
// а также вычисляет ContentHash от канонического JSON.
func NewMaterial(userID int64, params GenerationParams, content json.RawMessage) (Material, error) {
	if userID <= 0 {
		return Material{}, Invalid("user", "не указан пользователь материала")
	}
	if err := params.ValidateMeta(); err != nil {
		return Material{}, err
	}
	canonical, err := DecodeContent(params.Type, content)
	if err != nil {
		return Material{}, err
	}
	return Material{
		UserID:      userID,
		Topic:       strings.TrimSpace(params.Topic),
		Level:       params.Level,
		Type:        params.Type,
		Content:     canonical,
		ContentHash: ContentHash(canonical),
	}, nil
}

// MaterialSummary – строка списка материалов. Содержимое не передаётся:
// список показывает карточки, а полный JSON загружается при открытии (FR-11).
type MaterialSummary struct {
	ID        int64        `json:"id"`
	Topic     string       `json:"topic"`
	Type      MaterialType `json:"type"`
	Level     Level        `json:"level"`
	CreatedAt time.Time    `json:"created_at"`
}

// MaterialFilter – условия поиска и фильтрации списка (FR-11, FR-17).
// Пустая строка отключает соответствующее условие.
type MaterialFilter struct {
	Type  MaterialType
	Level Level
	Query string
}

// MaxSearchQueryLength – максимальная длина строки поиска (FR-17).
const MaxSearchQueryLength = 200
