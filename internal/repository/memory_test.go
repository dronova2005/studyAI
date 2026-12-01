package repository

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"studyai/internal/domain"
)

// testMaterial собирает материал для проверок хранилища.
func testMaterial(userID int64, topic, hash string) domain.Material {
	content, _ := json.Marshal(domain.Notes{
		Title: topic,
		Sections: []domain.Section{
			{Heading: "Р1", Text: "Т1"},
			{Heading: "Р2", Text: "Т2"},
			{Heading: "Р3", Text: "Т3"},
		},
	})
	return domain.Material{
		UserID:      userID,
		Topic:       topic,
		Level:       domain.LevelBasic,
		Type:        domain.TypeNotes,
		Content:     content,
		ContentHash: hash,
	}
}

// TestMemoryStoreUsers проверяет уникальность адреса и поиск пользователя.
func TestMemoryStoreUsers(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	user, err := store.Users().Create(ctx, "teacher@example.com", "hash")
	if err != nil {
		t.Fatalf("создание: %v", err)
	}
	if user.ID != 1 {
		t.Fatalf("идентификатор: %d", user.ID)
	}
	if user.CreatedAt.IsZero() {
		t.Fatal("дата создания не заполнена")
	}

	if _, err := store.Users().Create(ctx, "teacher@example.com", "hash"); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("ожидалась ErrDuplicate, получено %v", err)
	}

	found, err := store.Users().GetByEmail(ctx, "teacher@example.com")
	if err != nil || found.ID != user.ID {
		t.Fatalf("поиск по адресу: %+v, %v", found, err)
	}

	if _, err := store.Users().GetByID(ctx, 99); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("ожидалась ErrNotFound, получено %v", err)
	}
}

// TestMemoryStoreMaterials проверяет сохранение, уникальность хэша, порядок
// списка и фильтрацию по владельцу.
func TestMemoryStoreMaterials(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	owner, _ := store.Users().Create(ctx, "teacher@example.com", "hash")
	stranger, _ := store.Users().Create(ctx, "student@example.com", "hash")

	first, err := store.Materials().Create(ctx, testMaterial(owner.ID, "Первый", "a1"))
	if err != nil {
		t.Fatalf("создание: %v", err)
	}
	if _, err := store.Materials().Create(ctx, testMaterial(owner.ID, "Второй", "b2")); err != nil {
		t.Fatalf("создание: %v", err)
	}

	if _, err := store.Materials().Create(ctx, testMaterial(owner.ID, "Дубль", "a1")); !errors.Is(err, domain.ErrDuplicate) {
		t.Fatalf("ожидалась ErrDuplicate, получено %v", err)
	}

	if _, err := store.Materials().Create(ctx, testMaterial(999, "Без владельца", "c3")); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("ожидалась ErrValidation, получено %v", err)
	}

	items, err := store.Materials().List(ctx, owner.ID, domain.MaterialFilter{})
	if err != nil {
		t.Fatalf("список: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("материалов: %d", len(items))
	}

	// Список упорядочен «сначала новые»: второй созданный материал первый.
	if items[0].Topic != "Второй" {
		t.Fatalf("порядок: %q, %q", items[0].Topic, items[1].Topic)
	}

	if _, err := store.Materials().Get(ctx, stranger.ID, first.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("чужой материал доступен: %v", err)
	}

	if err := store.Materials().Delete(ctx, stranger.ID, first.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("чужой материал удалён: %v", err)
	}
	if err := store.Materials().Delete(ctx, owner.ID, first.ID); err != nil {
		t.Fatalf("удаление: %v", err)
	}
	if _, err := store.Materials().Get(ctx, owner.ID, first.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("материал не удалён: %v", err)
	}
}

// TestMemoryStoreFilters проверяет поиск без учёта регистра и фильтры.
func TestMemoryStoreFilters(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	owner, _ := store.Users().Create(ctx, "teacher@example.com", "hash")

	if _, err := store.Materials().Create(ctx, testMaterial(owner.ID, "Индексы в PostgreSQL", "a1")); err != nil {
		t.Fatalf("создание: %v", err)
	}
	testContent, _ := json.Marshal(domain.Test{
		Title: "Тест",
		Questions: []domain.Question{
			{Text: "в", Options: [4]string{"а", "б", "в", "г"}, Correct: 0},
		},
	})
	testItem := domain.Material{
		UserID: owner.ID, Topic: "Транзакции", Level: domain.LevelAdvanced,
		Type: domain.TypeTest, Content: testContent, ContentHash: "b2",
	}
	if _, err := store.Materials().Create(ctx, testItem); err != nil {
		t.Fatalf("создание: %v", err)
	}

	items, err := store.Materials().List(ctx, owner.ID, domain.MaterialFilter{Query: "ИНДЕКС"})
	if err != nil {
		t.Fatalf("список: %v", err)
	}
	if len(items) != 1 || items[0].Topic != "Индексы в PostgreSQL" {
		t.Fatalf("поиск: %+v", items)
	}

	items, err = store.Materials().List(ctx, owner.ID, domain.MaterialFilter{Type: domain.TypeTest})
	if err != nil {
		t.Fatalf("список: %v", err)
	}
	if len(items) != 1 || items[0].Type != domain.TypeTest {
		t.Fatalf("фильтр по типу: %+v", items)
	}

	items, err = store.Materials().List(ctx, owner.ID, domain.MaterialFilter{Level: domain.LevelBasic})
	if err != nil {
		t.Fatalf("список: %v", err)
	}
	if len(items) != 1 || items[0].Level != domain.LevelBasic {
		t.Fatalf("фильтр по уровню: %+v", items)
	}
}

// TestMemoryStoreRequests проверяет учёт обращений и расчёт окна лимита.
func TestMemoryStoreRequests(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	now := time.Now()
	if err := store.Requests().Create(ctx, 1, domain.StatusSuccess, 1); err != nil {
		t.Fatalf("запись: %v", err)
	}

	count, err := store.Requests().CountSince(ctx, 1, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("подсчёт: %v", err)
	}
	if count != 1 {
		t.Fatalf("обращений: %d", count)
	}

	// В окно «после завтрашнего момента» ничего не попадает.
	count, err = store.Requests().CountSince(ctx, 1, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("подсчёт: %v", err)
	}
	if count != 0 {
		t.Fatalf("обращений после окна: %d", count)
	}

	oldest, err := store.Requests().OldestSince(ctx, 1, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("самое старое обращение: %v", err)
	}
	if oldest.IsZero() {
		t.Fatal("время самого старого обращения не найдено")
	}

	empty, err := store.Requests().OldestSince(ctx, 2, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("самое старое обращение: %v", err)
	}
	if !empty.IsZero() {
		t.Fatalf("для другого пользователя ожидалось нулевое время, получено %s", empty)
	}
}

// TestMemoryStorePing проверяет, что хранилище в памяти всегда доступно.
func TestMemoryStorePing(t *testing.T) {
	if err := NewMemoryStore().Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}
