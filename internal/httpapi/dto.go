package httpapi

import (
	"encoding/json"
	"strings"
	"time"

	"studyai/internal/domain"
)

// Структуры запросов и ответов REST API.
//
// Они вынесены в отдельный файл, чтобы теги Gin и JSON не попадали в модели
// domain (подраздел 2.41): модели описывают предметную область, а эти
// структуры – транспортный формат конкретных конечных точек.

// registerRequest – тело POST /api/auth/register.
type registerRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// loginRequest – тело POST /api/auth/login.
type loginRequest struct {
	Email    string `json:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// generateRequest – тело POST /api/generate (FR-07).
type generateRequest struct {
	Topic         string `json:"topic" binding:"required"`
	Level         string `json:"level" binding:"required"`
	Type          string `json:"type" binding:"required"`
	QuestionCount int    `json:"question_count"`
}

// saveMaterialRequest – тело POST /api/materials (FR-10).
type saveMaterialRequest struct {
	Topic   string          `json:"topic" binding:"required"`
	Level   string          `json:"level" binding:"required"`
	Type    string          `json:"type" binding:"required"`
	Content json.RawMessage `json:"content" binding:"required"`
}

// params преобразует тело запроса в параметры генерации и проверяет их.
// Для конспекта число вопросов принудительно равно нулю (таблица 37).
func (r generateRequest) params() (domain.GenerationParams, error) {
	params := domain.GenerationParams{
		Topic:         strings.TrimSpace(r.Topic),
		Level:         domain.ParseLevel(r.Level),
		Type:          domain.ParseMaterialType(r.Type),
		QuestionCount: r.QuestionCount,
	}
	if params.Type == domain.TypeNotes {
		params.QuestionCount = 0
	}
	if err := params.Validate(); err != nil {
		return domain.GenerationParams{}, err
	}
	return params, nil
}

// params преобразует тело запроса сохранения материала. Число вопросов
// вычисляется из содержимого в сервисе.
func (r saveMaterialRequest) params() domain.GenerationParams {
	return domain.GenerationParams{
		Topic: strings.TrimSpace(r.Topic),
		Level: domain.ParseLevel(r.Level),
		Type:  domain.ParseMaterialType(r.Type),
	}
}

// userResponse – учётная запись в ответах API. Хэш пароля не выводится никогда.
type userResponse struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// newUserResponse преобразует модель в транспортную структуру.
func newUserResponse(user domain.User) userResponse {
	return userResponse{ID: user.ID, Email: user.Email, CreatedAt: user.CreatedAt}
}

// authResponse – ответ регистрации и входа.
type authResponse struct {
	User userResponse `json:"user"`
}

// generateResponse – ответ POST /api/generate: материал и остаток лимита.
type generateResponse struct {
	Topic         string              `json:"topic"`
	Level         domain.Level        `json:"level"`
	Type          domain.MaterialType `json:"type"`
	QuestionCount int                 `json:"question_count"`
	Content       json.RawMessage     `json:"content"`
	Attempts      int                 `json:"attempts"`
	Remaining     int                 `json:"remaining"`
}

// materialResponse – сохранённый материал в ответах API.
type materialResponse struct {
	ID        int64               `json:"id"`
	Topic     string              `json:"topic"`
	Level     domain.Level        `json:"level"`
	Type      domain.MaterialType `json:"type"`
	Content   json.RawMessage     `json:"content"`
	CreatedAt time.Time           `json:"created_at"`
}

// newMaterialResponse преобразует модель в транспортную структуру.
func newMaterialResponse(material domain.Material) materialResponse {
	return materialResponse{
		ID:        material.ID,
		Topic:     material.Topic,
		Level:     material.Level,
		Type:      material.Type,
		Content:   material.Content,
		CreatedAt: material.CreatedAt,
	}
}

// materialListResponse – ответ GET /api/materials.
type materialListResponse struct {
	Items []domain.MaterialSummary `json:"items"`
	Total int                      `json:"total"`
}

// healthResponse – ответ GET /api/health.
type healthResponse struct {
	Status string `json:"status"`
	DB     string `json:"db"`
	Env    string `json:"env,omitempty"`
}
