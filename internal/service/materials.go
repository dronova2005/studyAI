package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"studyai/internal/domain"
)

// MaterialStore – часть репозитория материалов, нужная сервису материалов.
type MaterialStore interface {
	// Create сохраняет материал и возвращает запись с id и датой создания.
	Create(ctx context.Context, material domain.Material) (domain.Material, error)
	// List возвращает карточки материалов пользователя по фильтру.
	List(ctx context.Context, userID int64, filter domain.MaterialFilter) ([]domain.MaterialSummary, error)
	// Get возвращает материал пользователя или ErrNotFound.
	Get(ctx context.Context, userID, id int64) (domain.Material, error)
	// Delete удаляет материал пользователя или возвращает ErrNotFound.
	Delete(ctx context.Context, userID, id int64) error
}

// MaterialService – сохранение, поиск, просмотр и удаление материалов
// (FR-10 – FR-13, FR-17).
type MaterialService struct {
	store MaterialStore
}

// NewMaterialService создаёт сервис материалов.
func NewMaterialService(store MaterialStore) *MaterialService { return &MaterialService{store: store} }

// Save проверяет содержимое тем же валидатором, что и ответ модели, вычисляет
// content_hash и сохраняет материал.
//
// Повторное сохранение того же содержимого даёт ErrDuplicate (409), а не дубль
// в БД: уникальность обеспечивает ограничение UNIQUE (user_id, content_hash).
func (s *MaterialService) Save(ctx context.Context, userID int64, params domain.GenerationParams, content json.RawMessage) (domain.Material, error) {
	// Структура проверяется до создания модели: в модель попадает уже
	// канонический JSON, а хэш считается от него.
	canonical, err := domain.DecodeContent(params.Type, content)
	if err != nil {
		return domain.Material{}, err
	}

	// Число вопросов вычисляется из содержимого: клиент может его не присылать,
	// а для сохранения оно должно пройти те же границы 5–20 (FR-06).
	params.QuestionCount = domain.QuestionCount(params.Type, canonical)
	if err := params.Validate(); err != nil {
		return domain.Material{}, err
	}

	material, err := domain.NewMaterial(userID, params, canonical)
	if err != nil {
		return domain.Material{}, err
	}

	saved, err := s.store.Create(ctx, material)
	if err != nil {
		if errors.Is(err, domain.ErrDuplicate) {
			return domain.Material{}, domain.Wrap(domain.ErrDuplicate, "материал уже сохранён")
		}
		return domain.Material{}, err
	}
	return saved, nil
}

// List проверяет фильтры и возвращает карточки материалов пользователя.
func (s *MaterialService) List(ctx context.Context, userID int64, filter domain.MaterialFilter) ([]domain.MaterialSummary, error) {
	filter.Query = strings.TrimSpace(filter.Query)
	switch {
	case utf8.RuneCountInString(filter.Query) > domain.MaxSearchQueryLength:
		return nil, domain.Invalid("q", "строка поиска длиннее 200 символов")
	case filter.Type != "" && !filter.Type.Valid():
		return nil, domain.Invalid("type", "недопустимый тип материала: ожидается notes или test")
	case filter.Level != "" && !filter.Level.Valid():
		return nil, domain.Invalid("level", "недопустимый уровень: ожидается basic, intermediate или advanced")
	}

	items, err := s.store.List(ctx, userID, filter)
	if err != nil {
		return nil, err
	}
	if items == nil {
		// Пустой список должен сериализоваться как [], а не null.
		items = []domain.MaterialSummary{}
	}
	return items, nil
}

// Get возвращает материал по идентификатору.
//
// Для чужого материала возвращается та же ошибка ErrNotFound, что и для
// несуществующего: так нельзя узнать, есть ли запись с данным id у другого
// пользователя (NFR-05).
func (s *MaterialService) Get(ctx context.Context, userID, id int64) (domain.Material, error) {
	if id <= 0 {
		return domain.Material{}, domain.Invalid("id", "некорректный идентификатор материала")
	}
	return s.store.Get(ctx, userID, id)
}

// Delete удаляет материал пользователя.
func (s *MaterialService) Delete(ctx context.Context, userID, id int64) error {
	if id <= 0 {
		return domain.Invalid("id", "некорректный идентификатор материала")
	}
	return s.store.Delete(ctx, userID, id)
}
