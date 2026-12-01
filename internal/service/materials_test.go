package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"studyai/internal/domain"
	"studyai/internal/repository"
)

// materialsFixture – сервис материалов на хранилище в памяти и два
// пользователя: владелец материалов и посторонний.
type materialsFixture struct {
	svc        *MaterialService
	store      *repository.MemoryStore
	ownerID    int64
	strangerID int64
}

// newMaterialsFixture создаёт тестовое окружение.
func newMaterialsFixture(t *testing.T) *materialsFixture {
	t.Helper()
	ctx := context.Background()

	store := repository.NewMemoryStore()
	owner, err := store.Users().Create(ctx, "teacher@example.com", "hash")
	if err != nil {
		t.Fatalf("создание пользователя: %v", err)
	}
	stranger, err := store.Users().Create(ctx, "student@example.com", "hash")
	if err != nil {
		t.Fatalf("создание пользователя: %v", err)
	}

	return &materialsFixture{
		svc:        NewMaterialService(store.Materials()),
		store:      store,
		ownerID:    owner.ID,
		strangerID: stranger.ID,
	}
}

// TestSaveMaterial проверяет сохранение конспекта: владелец, тема и хэш.
func TestSaveMaterial(t *testing.T) {
	fixture := newMaterialsFixture(t)
	ctx := context.Background()

	params := domain.GenerationParams{Topic: "  Индексы  ", Level: domain.LevelIntermediate, Type: domain.TypeNotes}
	saved, err := fixture.svc.Save(ctx, fixture.ownerID, params, json.RawMessage(validNotesJSON()))
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if saved.ID == 0 {
		t.Fatal("не присвоен идентификатор")
	}
	if saved.UserID != fixture.ownerID {
		t.Fatalf("владелец: %d", saved.UserID)
	}
	if saved.Topic != "Индексы" {
		t.Fatalf("тема: %q", saved.Topic)
	}
	if len(saved.ContentHash) != 64 {
		t.Fatalf("хэш: %q", saved.ContentHash)
	}
	if !json.Valid(saved.Content) {
		t.Fatalf("содержимое не является JSON: %s", saved.Content)
	}
}

// TestSaveMaterialDuplicate проверяет защиту от дублей: то же содержимое с
// другими пробелами даёт ErrDuplicate, а не вторую запись.
func TestSaveMaterialDuplicate(t *testing.T) {
	fixture := newMaterialsFixture(t)
	ctx := context.Background()
	params := domain.GenerationParams{Topic: "Тема", Level: domain.LevelBasic, Type: domain.TypeNotes}

	if _, err := fixture.svc.Save(ctx, fixture.ownerID, params, json.RawMessage(validNotesJSON())); err != nil {
		t.Fatalf("первое сохранение: %v", err)
	}

	spaced := `{
		"title": "Конспект",
		"sections": [
			{"heading": "Раздел 1", "text": "Текст 1."},
			{"heading": "Раздел 2", "text": "Текст 2."},
			{"heading": "Раздел 3", "text": "Текст 3."}
		]
	}`
	_, err := fixture.svc.Save(ctx, fixture.ownerID, params, json.RawMessage(spaced))
	if !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("ожидалась ErrDuplicate, получено %v", err)
	}
	if !strings.Contains(err.Error(), "уже сохранён") {
		t.Fatalf("сообщение должно быть понятным: %v", err)
	}
}

// TestSaveMaterialValidatesContent проверяет, что содержимое проверяется тем же
// валидатором, что и ответ модели: тест из четырёх вопросов не сохраняется.
func TestSaveMaterialValidatesContent(t *testing.T) {
	fixture := newMaterialsFixture(t)
	ctx := context.Background()

	params := domain.GenerationParams{Topic: "Тема", Level: domain.LevelBasic, Type: domain.TypeTest}
	_, err := fixture.svc.Save(ctx, fixture.ownerID, params, json.RawMessage(validTestJSON(4)))
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("ожидалась ErrValidation, получено %v", err)
	}
}

// TestSaveMaterialValidatesTopic проверяет границу длины темы.
func TestSaveMaterialValidatesTopic(t *testing.T) {
	fixture := newMaterialsFixture(t)
	ctx := context.Background()

	params := domain.GenerationParams{Topic: strings.Repeat("я", 201), Level: domain.LevelBasic, Type: domain.TypeNotes}
	_, err := fixture.svc.Save(ctx, fixture.ownerID, params, json.RawMessage(validNotesJSON()))
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("ожидалась ErrValidation, получено %v", err)
	}
}

// TestGetMaterialOwnership проверяет, что чужой материал неотличим от
// несуществующего (NFR-05).
func TestGetMaterialOwnership(t *testing.T) {
	fixture := newMaterialsFixture(t)
	ctx := context.Background()
	params := domain.GenerationParams{Topic: "Тема", Level: domain.LevelBasic, Type: domain.TypeNotes}

	saved, err := fixture.svc.Save(ctx, fixture.ownerID, params, json.RawMessage(validNotesJSON()))
	if err != nil {
		t.Fatalf("сохранение: %v", err)
	}

	if _, err := fixture.svc.Get(ctx, fixture.ownerID, saved.ID); err != nil {
		t.Fatalf("владелец не получил материал: %v", err)
	}
	if _, err := fixture.svc.Get(ctx, fixture.strangerID, saved.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("для чужого материала ожидалась ErrNotFound, получено %v", err)
	}
}

// TestListMaterialFilters проверяет фильтры и поиск без учёта регистра.
func TestListMaterialFilters(t *testing.T) {
	fixture := newMaterialsFixture(t)
	ctx := context.Background()

	seed := []struct {
		params  domain.GenerationParams
		content string
	}{
		{domain.GenerationParams{Topic: "Индексы в PostgreSQL", Level: domain.LevelIntermediate, Type: domain.TypeNotes}, validNotesJSON()},
		{domain.GenerationParams{Topic: "Транзакции и ACID", Level: domain.LevelAdvanced, Type: domain.TypeTest, QuestionCount: 5}, validTestJSON(5)},
	}
	for _, item := range seed {
		if _, err := fixture.svc.Save(ctx, fixture.ownerID, item.params, json.RawMessage(item.content)); err != nil {
			t.Fatalf("подготовка данных: %v", err)
		}
	}

	t.Run("все материалы", func(t *testing.T) {
		items, err := fixture.svc.List(ctx, fixture.ownerID, domain.MaterialFilter{})
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if len(items) != 2 {
			t.Fatalf("материалов: %d", len(items))
		}
	})

	t.Run("поиск без учёта регистра", func(t *testing.T) {
		items, err := fixture.svc.List(ctx, fixture.ownerID, domain.MaterialFilter{Query: "индЕКС"})
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if len(items) != 1 || items[0].Topic != "Индексы в PostgreSQL" {
			t.Fatalf("найдено: %+v", items)
		}
	})

	t.Run("фильтр по типу", func(t *testing.T) {
		items, err := fixture.svc.List(ctx, fixture.ownerID, domain.MaterialFilter{Type: domain.TypeTest})
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if len(items) != 1 || items[0].Type != domain.TypeTest {
			t.Fatalf("найдено: %+v", items)
		}
	})

	t.Run("фильтр по уровню", func(t *testing.T) {
		items, err := fixture.svc.List(ctx, fixture.ownerID, domain.MaterialFilter{Level: domain.LevelIntermediate})
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if len(items) != 1 || items[0].Level != domain.LevelIntermediate {
			t.Fatalf("найдено: %+v", items)
		}
	})

	t.Run("чужой список пуст", func(t *testing.T) {
		items, err := fixture.svc.List(ctx, fixture.strangerID, domain.MaterialFilter{})
		if err != nil {
			t.Fatalf("неожиданная ошибка: %v", err)
		}
		if len(items) != 0 {
			t.Fatalf("материалов у постороннего: %d", len(items))
		}
	})

	t.Run("недопустимый тип", func(t *testing.T) {
		_, err := fixture.svc.List(ctx, fixture.ownerID, domain.MaterialFilter{Type: domain.MaterialType("quiz")})
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("ожидалась ErrValidation, получено %v", err)
		}
	})

	t.Run("длинная строка поиска", func(t *testing.T) {
		_, err := fixture.svc.List(ctx, fixture.ownerID, domain.MaterialFilter{Query: strings.Repeat("я", 201)})
		if !errors.Is(err, domain.ErrValidation) {
			t.Fatalf("ожидалась ErrValidation, получено %v", err)
		}
	})
}

// TestDeleteMaterial проверяет удаление и повторное удаление.
func TestDeleteMaterial(t *testing.T) {
	fixture := newMaterialsFixture(t)
	ctx := context.Background()
	params := domain.GenerationParams{Topic: "Тема", Level: domain.LevelBasic, Type: domain.TypeNotes}

	saved, err := fixture.svc.Save(ctx, fixture.ownerID, params, json.RawMessage(validNotesJSON()))
	if err != nil {
		t.Fatalf("сохранение: %v", err)
	}

	if err := fixture.svc.Delete(ctx, fixture.strangerID, saved.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("чужой материал удалён или ошибка не та: %v", err)
	}
	if err := fixture.svc.Delete(ctx, fixture.ownerID, saved.ID); err != nil {
		t.Fatalf("удаление владельцем: %v", err)
	}
	if err := fixture.svc.Delete(ctx, fixture.ownerID, saved.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("повторное удаление должно давать ErrNotFound, получено %v", err)
	}
}

// TestMaterialInvalidID проверяет отказ на некорректный идентификатор.
func TestMaterialInvalidID(t *testing.T) {
	fixture := newMaterialsFixture(t)
	ctx := context.Background()

	if _, err := fixture.svc.Get(ctx, fixture.ownerID, 0); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("ожидалась ErrValidation, получено %v", err)
	}
	if err := fixture.svc.Delete(ctx, fixture.ownerID, -1); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("ожидалась ErrValidation, получено %v", err)
	}
}
