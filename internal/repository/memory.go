package repository

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"studyai/internal/domain"
)

// MemoryStore – хранилище в памяти, повторяющее контракты репозиториев
// PostgreSQL.
//
// Оно нужно для двух задач: демонстрационный режим (-demo) позволяет запустить
// проект без Docker и без базы, а тесты получают быстрое изолированное
// хранилище. Поведение совпадает с PostgreSQL в той части, которая важна
// бизнес-логике: уникальность email и content_hash, фильтрация по владельцу,
// порядок «сначала новые», ограничение 500 записей.
type MemoryStore struct {
	mu    sync.Mutex
	data  *memoryData
	clock func() time.Time
}

// memoryData – состояние хранилища. Доступ всегда идёт под mutex.
type memoryData struct {
	nextUserID     int64
	nextMaterialID int64
	nextRequestID  int64
	users          map[int64]domain.User
	emailIndex     map[string]int64
	materials      []domain.Material
	requests       []memoryRequest
}

// memoryRequest – запись generation_requests в памяти.
type memoryRequest struct {
	ID        int64
	UserID    int64
	Status    string
	Attempts  int
	CreatedAt time.Time
}

// NewMemoryStore создаёт пустое хранилище в памяти.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		data: &memoryData{
			users:      make(map[int64]domain.User),
			emailIndex: make(map[string]int64),
		},
		clock: time.Now,
	}
}

// Users возвращает реализацию UserStore.
func (s *MemoryStore) Users() *MemoryUserRepository { return &MemoryUserRepository{store: s} }

// Materials возвращает реализацию MaterialStore.
func (s *MemoryStore) Materials() *MemoryMaterialRepository {
	return &MemoryMaterialRepository{store: s}
}

// Requests возвращает реализацию RequestCounter.
func (s *MemoryStore) Requests() *MemoryRequestRepository {
	return &MemoryRequestRepository{store: s}
}

// Ping нужен обработчику /api/health: у хранилища в памяти нечего проверять,
// поэтому оно всегда доступно.
func (s *MemoryStore) Ping(context.Context) error { return nil }

// MemoryUserRepository – пользователи в памяти.
type MemoryUserRepository struct {
	store *MemoryStore
}

// Create добавляет пользователя, проверяя уникальность адреса.
func (r *MemoryUserRepository) Create(_ context.Context, email, passwordHash string) (domain.User, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if _, exists := r.store.data.emailIndex[email]; exists {
		return domain.User{}, domain.ErrDuplicate
	}
	r.store.data.nextUserID++
	user := domain.User{
		ID:           r.store.data.nextUserID,
		Email:        email,
		PasswordHash: passwordHash,
		CreatedAt:    r.store.clock(),
	}
	r.store.data.users[user.ID] = user
	r.store.data.emailIndex[email] = user.ID
	return user, nil
}

// GetByEmail находит пользователя по адресу.
func (r *MemoryUserRepository) GetByEmail(_ context.Context, email string) (domain.User, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	id, ok := r.store.data.emailIndex[email]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return r.store.data.users[id], nil
}

// GetByID находит пользователя по идентификатору.
func (r *MemoryUserRepository) GetByID(_ context.Context, id int64) (domain.User, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	user, ok := r.store.data.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return user, nil
}

// MemoryMaterialRepository – материалы в памяти.
type MemoryMaterialRepository struct {
	store *MemoryStore
}

// Create сохраняет материал, проверяя уникальность (user_id, content_hash).
func (r *MemoryMaterialRepository) Create(_ context.Context, material domain.Material) (domain.Material, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if _, ok := r.store.data.users[material.UserID]; !ok {
		return domain.Material{}, domain.ErrValidation
	}
	for _, existing := range r.store.data.materials {
		if existing.UserID == material.UserID && existing.ContentHash == material.ContentHash {
			return domain.Material{}, domain.ErrDuplicate
		}
	}

	r.store.data.nextMaterialID++
	material.ID = r.store.data.nextMaterialID
	material.CreatedAt = r.store.clock()
	r.store.data.materials = append(r.store.data.materials, material)
	return material, nil
}

// List возвращает карточки материалов пользователя по фильтру.
func (r *MemoryMaterialRepository) List(_ context.Context, userID int64, filter domain.MaterialFilter) ([]domain.MaterialSummary, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	query := strings.ToLower(strings.TrimSpace(filter.Query))
	items := make([]domain.MaterialSummary, 0, 16)
	for _, material := range r.store.data.materials {
		if material.UserID != userID {
			continue
		}
		if filter.Type != "" && material.Type != filter.Type {
			continue
		}
		if filter.Level != "" && material.Level != filter.Level {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(material.Topic), query) {
			continue
		}
		items = append(items, domain.MaterialSummary{
			ID:        material.ID,
			Topic:     material.Topic,
			Type:      material.Type,
			Level:     material.Level,
			CreatedAt: material.CreatedAt,
		})
	}

	// Порядок как в SQL: сначала новые, при равном времени – по id.
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	if len(items) > listLimit {
		items = items[:listLimit]
	}
	return items, nil
}

// Get возвращает материал пользователя.
func (r *MemoryMaterialRepository) Get(_ context.Context, userID, id int64) (domain.Material, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, material := range r.store.data.materials {
		if material.ID == id && material.UserID == userID {
			return material, nil
		}
	}
	// Чужой материал неотличим от несуществующего (NFR-05).
	return domain.Material{}, domain.ErrNotFound
}

// Delete удаляет материал пользователя.
func (r *MemoryMaterialRepository) Delete(_ context.Context, userID, id int64) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for i, material := range r.store.data.materials {
		if material.ID != id || material.UserID != userID {
			continue
		}
		r.store.data.materials = append(r.store.data.materials[:i], r.store.data.materials[i+1:]...)
		return nil
	}
	return domain.ErrNotFound
}

// MemoryRequestRepository – обращения к модели в памяти.
type MemoryRequestRepository struct {
	store *MemoryStore
}

// Create записывает обращение к модели.
func (r *MemoryRequestRepository) Create(_ context.Context, userID int64, status string, attempts int) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	r.store.data.nextRequestID++
	r.store.data.requests = append(r.store.data.requests, memoryRequest{
		ID:        r.store.data.nextRequestID,
		UserID:    userID,
		Status:    status,
		Attempts:  attempts,
		CreatedAt: r.store.clock(),
	})
	return nil
}

// requestsSince возвращает обращения пользователя после момента since.
// Вызывается под захваченным mutex.
func (r *MemoryRequestRepository) requestsSince(userID int64, since time.Time) []memoryRequest {
	result := make([]memoryRequest, 0, len(r.store.data.requests))
	for _, request := range r.store.data.requests {
		if request.UserID == userID && request.CreatedAt.After(since) {
			result = append(result, request)
		}
	}
	return result
}

// CountSince возвращает число обращений пользователя после момента since.
func (r *MemoryRequestRepository) CountSince(_ context.Context, userID int64, since time.Time) (int, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	return len(r.requestsSince(userID, since)), nil
}

// OldestSince возвращает время самого старого обращения после since.
func (r *MemoryRequestRepository) OldestSince(_ context.Context, userID int64, since time.Time) (time.Time, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	requests := r.requestsSince(userID, since)
	if len(requests) == 0 {
		return time.Time{}, nil
	}
	oldest := requests[0].CreatedAt
	for _, request := range requests[1:] {
		if request.CreatedAt.Before(oldest) {
			oldest = request.CreatedAt
		}
	}
	return oldest, nil
}
