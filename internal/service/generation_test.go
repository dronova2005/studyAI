package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"studyai/internal/domain"
	"studyai/internal/llm"
)

// stubProvider – заглушка модели: отдаёт заранее подготовленные ответы по
// порядку и считает обращения.
type stubProvider struct {
	responses []string
	err       error
	calls     int
}

// Complete реализует llm.Provider.
func (s *stubProvider) Complete(_ context.Context, _ llm.Prompt) (string, error) {
	index := s.calls
	s.calls++
	if s.err != nil {
		return "", s.err
	}
	if index < len(s.responses) {
		return s.responses[index], nil
	}
	return "", errors.New("stub: ответ не подготовлен")
}

// recordedRequest – запись об обращении к модели.
type recordedRequest struct {
	userID   int64
	status   string
	attempts int
}

// stubCounter – заглушка учёта обращений.
type stubCounter struct {
	records  []recordedRequest
	count    int
	oldest   time.Time
	countErr error
}

// Create реализует RequestCounter.
func (s *stubCounter) Create(_ context.Context, userID int64, status string, attempts int) error {
	s.records = append(s.records, recordedRequest{userID: userID, status: status, attempts: attempts})
	return nil
}

// CountSince реализует RequestCounter.
func (s *stubCounter) CountSince(_ context.Context, _ int64, _ time.Time) (int, error) {
	return s.count, s.countErr
}

// OldestSince реализует RequestCounter.
func (s *stubCounter) OldestSince(_ context.Context, _ int64, _ time.Time) (time.Time, error) {
	return s.oldest, nil
}

// newGenerationService собирает сервис с заглушками.
func newGenerationService(provider llm.Provider, counter *stubCounter, limit int) *GenerationService {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewGenerationService(provider, counter, limit, 2*time.Second, logger)
}

// TestGenerateRetriesInvalidStructure проверяет цикл повторов FR-08: два
// неверных ответа и один верный дают успех с числом попыток 3.
func TestGenerateRetriesInvalidStructure(t *testing.T) {
	provider := &stubProvider{responses: []string{
		`{"title": "Тест", "questions": [`,
		"null",
		validTestJSON(5),
	}}
	counter := &stubCounter{count: 2}
	svc := newGenerationService(provider, counter, 10)

	result, err := svc.Generate(context.Background(), 1, testParams(5))
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if result.Attempts != 3 {
		t.Fatalf("попыток: %d", result.Attempts)
	}
	if result.Remaining != 7 {
		t.Fatalf("остаток лимита: %d, ожидалось 7", result.Remaining)
	}
	if provider.calls != 3 {
		t.Fatalf("обращений к модели: %d", provider.calls)
	}
	if len(counter.records) != 1 {
		t.Fatalf("записей об обращении: %d, ожидалась одна", len(counter.records))
	}
	if counter.records[0].status != domain.StatusSuccess || counter.records[0].attempts != 3 {
		t.Fatalf("запись: %+v", counter.records[0])
	}
}

// TestGenerateGivesUpAfterThreeAttempts проверяет, что после трёх неверных
// ответов возвращается ErrInvalidStructure, а запись одна со статусом failed.
func TestGenerateGivesUpAfterThreeAttempts(t *testing.T) {
	broken := `{"title": "Тест", "questions": [`
	provider := &stubProvider{responses: []string{broken, broken, broken}}
	counter := &stubCounter{}
	svc := newGenerationService(provider, counter, 10)

	_, err := svc.Generate(context.Background(), 1, testParams(5))
	if !errors.Is(err, domain.ErrInvalidStructure) {
		t.Fatalf("ожидалась ErrInvalidStructure, получено %v", err)
	}
	if provider.calls != 3 {
		t.Fatalf("обращений к модели: %d", provider.calls)
	}
	if len(counter.records) != 1 {
		t.Fatalf("записей: %d", len(counter.records))
	}
	if counter.records[0].status != domain.StatusFailed || counter.records[0].attempts != 3 {
		t.Fatalf("запись: %+v", counter.records[0])
	}
}

// TestGenerateDoesNotRetryTransportError проверяет, что тайм-аут модели не
// повторяется: общее ожидание не должно расти (NFR-02).
func TestGenerateDoesNotRetryTransportError(t *testing.T) {
	provider := &stubProvider{err: fmt.Errorf("%w: тест", domain.ErrLLMTimeout)}
	counter := &stubCounter{}
	svc := newGenerationService(provider, counter, 10)

	_, err := svc.Generate(context.Background(), 1, testParams(5))
	if !errors.Is(err, domain.ErrLLMTimeout) {
		t.Fatalf("ожидалась ErrLLMTimeout, получено %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("обращений к модели: %d, ожидалось одно", provider.calls)
	}
	if len(counter.records) != 1 || counter.records[0].status != domain.StatusFailed {
		t.Fatalf("записи: %+v", counter.records)
	}
}

// TestGenerateRateLimited проверяет отказ по лимиту: ошибка содержит время до
// освобождения, а обращение к модели не выполняется (FR-15).
func TestGenerateRateLimited(t *testing.T) {
	provider := &stubProvider{}
	counter := &stubCounter{
		count:  10,
		oldest: time.Now().Add(-30 * time.Minute),
	}
	svc := newGenerationService(provider, counter, 10)

	_, err := svc.Generate(context.Background(), 1, testParams(5))

	var rateErr *domain.RateLimitError
	if !errors.As(err, &rateErr) {
		t.Fatalf("ожидалась ошибка лимита, получено %v", err)
	}
	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("ошибка должна оборачивать ErrRateLimited: %v", err)
	}
	if minutes := rateErr.RetryAfterMinutes(); minutes < 29 || minutes > 31 {
		t.Fatalf("минут до освобождения: %d", minutes)
	}
	if provider.calls != 0 {
		t.Fatalf("модель не должна вызываться, обращений: %d", provider.calls)
	}
	if len(counter.records) != 0 {
		t.Fatalf("отклонённый запрос не должен записываться: %+v", counter.records)
	}
}

// TestGenerateValidatesParams проверяет, что недопустимые параметры
// отклоняются до обращения к модели и до записи в generation_requests.
func TestGenerateValidatesParams(t *testing.T) {
	provider := &stubProvider{responses: []string{validTestJSON(5)}}
	counter := &stubCounter{}
	svc := newGenerationService(provider, counter, 10)

	_, err := svc.Generate(context.Background(), 1, testParams(4))
	if !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("ожидалась ErrValidation, получено %v", err)
	}
	if provider.calls != 0 {
		t.Fatalf("модель не должна вызываться, обращений: %d", provider.calls)
	}
	if len(counter.records) != 0 {
		t.Fatalf("запись не должна создаваться: %+v", counter.records)
	}
}

// TestGenerateCountsRemaining проверяет расчёт остатка лимита.
func TestGenerateCountsRemaining(t *testing.T) {
	provider := &stubProvider{responses: []string{validNotesJSON()}}
	counter := &stubCounter{count: 2}
	svc := newGenerationService(provider, counter, 5)

	result, err := svc.Generate(context.Background(), 1, notesParams())
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if result.Remaining != 2 {
		t.Fatalf("остаток: %d, ожидалось 2", result.Remaining)
	}
	if result.Content.Type != domain.TypeNotes {
		t.Fatalf("тип содержимого: %q", result.Content.Type)
	}
}

// TestGenerateRequiresUser проверяет отказ при отсутствии пользователя.
func TestGenerateRequiresUser(t *testing.T) {
	svc := newGenerationService(&stubProvider{}, &stubCounter{}, 10)
	if _, err := svc.Generate(context.Background(), 0, notesParams()); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("ожидалась ErrValidation, получено %v", err)
	}
}

// TestGenerateCountError проверяет, что ошибка хранилища не теряется.
func TestGenerateCountError(t *testing.T) {
	counter := &stubCounter{countErr: errors.New("база недоступна")}
	svc := newGenerationService(&stubProvider{}, counter, 10)

	if _, err := svc.Generate(context.Background(), 1, notesParams()); err == nil {
		t.Fatal("ожидалась ошибка хранилища")
	}
}
