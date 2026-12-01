package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"studyai/internal/domain"
	"studyai/internal/llm"
)

// Повторный запрос к модели выполняется только при неверной структуре ответа
// (FR-08). Всего попыток три: первая и две повторные.
const (
	maxRetries    = 2
	totalAttempts = 1 + maxRetries
	// recordTimeout ограничивает запись в generation_requests, когда общий
	// контекст уже отменён (например, истёк тайм-аут ожидания модели).
	recordTimeout = 5 * time.Second
)

// RequestCounter – часть репозитория запросов, нужная сервису генерации.
// Интерфейс описан в пакете сервиса, поэтому сервис не зависит от repository
// и тестируется заглушкой (окружающие пакеты не импортируются).
type RequestCounter interface {
	// Create записывает факт обращения к модели со статусом и числом попыток.
	Create(ctx context.Context, userID int64, status string, attempts int) error
	// CountSince возвращает число обращений пользователя после момента since.
	CountSince(ctx context.Context, userID int64, since time.Time) (int, error)
	// OldestSince возвращает время самого старого обращения после since;
	// нулевое время означает, что обращений нет.
	OldestSince(ctx context.Context, userID int64, since time.Time) (time.Time, error)
}

// Result – результат успешной генерации.
type Result struct {
	// Params – параметры, по которым построен материал.
	Params domain.GenerationParams
	// Content – проверенное содержимое в каноническом JSON.
	Content domain.Content
	// Attempts – сколько обращений к модели потребовалось (1–3).
	Attempts int
	// Remaining – сколько генераций осталось у пользователя в текущем часе.
	Remaining int
}

// GenerationService – бизнес-логика генерации материала (FR-07, FR-08, FR-14,
// FR-15, FR-18).
type GenerationService struct {
	llm      llm.Provider
	requests RequestCounter
	limit    int
	timeout  time.Duration
	log      *slog.Logger
	now      func() time.Time
}

// NewGenerationService создаёт сервис генерации.
//
// provider – адаптер модели (OpenAIProvider или FakeProvider), requests –
// хранилище обращений, limit – лимит генераций в час, timeout – общий срок
// ожидания всех попыток.
func NewGenerationService(provider llm.Provider, requests RequestCounter, limit int, timeout time.Duration, logger *slog.Logger) *GenerationService {
	if logger == nil {
		logger = slog.Default()
	}
	if limit <= 0 {
		limit = 1
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &GenerationService{
		llm:      provider,
		requests: requests,
		limit:    limit,
		timeout:  timeout,
		log:      logger,
		now:      time.Now,
	}
}

// Generate проверяет параметры и лимит, обращается к модели, проверяет
// структуру ответа и записывает результат в generation_requests.
//
// Порядок шагов важен: отклонённый запрос (неверные параметры или превышенный
// лимит) в таблицу не записывается и лимит не расходует, а повторы по FR-08
// относятся к одной записи и потому лимит тоже не уменьшают (подраздел 2.17).
func (s *GenerationService) Generate(ctx context.Context, userID int64, params domain.GenerationParams) (Result, error) {
	if userID <= 0 {
		return Result{}, domain.Invalid("user", "не указан пользователь")
	}
	if err := params.Validate(); err != nil {
		return Result{}, err
	}

	now := s.now()
	since := now.Add(-time.Hour)

	used, err := s.requests.CountSince(ctx, userID, since)
	if err != nil {
		return Result{}, fmt.Errorf("service: подсчёт обращений за час: %w", err)
	}
	if used >= s.limit {
		return Result{}, s.rateLimitError(ctx, userID, used, since, now)
	}

	// Один контекст и общий срок на все попытки: общее ожидание не превышает
	// LLM_TIMEOUT (NFR-02), поэтому повторная попытка не удлиняет ответ вдвое.
	llmCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	prompt := BuildPrompt(params)
	s.log.Debug("generation started", "user", userID, "type", params.Type, "attempts", totalAttempts,
		"prompt_preview", PromptPreview(prompt))

	var lastErr error
	for attempt := 1; attempt <= totalAttempts; attempt++ {
		raw, err := s.llm.Complete(llmCtx, prompt)
		if err != nil {
			s.record(ctx, userID, domain.StatusFailed, attempt)
			s.log.Error("llm call failed", "user", userID, "attempt", attempt, "err", err)
			// Сетевую ошибку, тайм-аут и лимит поставщика не повторяем:
			// повтор не поможет, а ожидание пользователя вырастет.
			return Result{}, err
		}

		content, err := ValidateContent(params, raw)
		if err == nil {
			s.record(ctx, userID, domain.StatusSuccess, attempt)
			remaining := s.limit - used - 1
			if remaining < 0 {
				remaining = 0
			}
			s.log.Info("generation succeeded", "user", userID, "attempt", attempt, "remaining", remaining)
			return Result{Params: params, Content: content, Attempts: attempt, Remaining: remaining}, nil
		}

		lastErr = err
		s.log.Warn("invalid llm structure", "user", userID, "attempt", attempt,
			"reason", err, "prompt_preview", PromptPreview(prompt))
		if llmCtx.Err() != nil {
			// Повторять уже нечего: срок истёк во время проверки.
			s.record(ctx, userID, domain.StatusFailed, attempt)
			return Result{}, fmt.Errorf("%w: %v", domain.ErrLLMTimeout, llmCtx.Err())
		}
	}

	s.record(ctx, userID, domain.StatusFailed, totalAttempts)
	return Result{}, fmt.Errorf("%w: после %d попыток: %v", domain.ErrInvalidStructure, totalAttempts, lastErr)
}

// rateLimitError рассчитывает, через сколько минут освободится лимит: по
// времени самого старого обращения в текущем окне (FR-15).
func (s *GenerationService) rateLimitError(ctx context.Context, userID int64, used int, since, now time.Time) error {
	retryAfter := time.Minute
	oldest, err := s.requests.OldestSince(ctx, userID, since)
	if err != nil {
		// Точное время недоступно – сообщаем минимальную задержку, но не
		// скрываем отказ от пользователя.
		s.log.Warn("rate limit: oldest request lookup failed", "user", userID, "err", err)
	} else if !oldest.IsZero() {
		retryAfter = oldest.Add(time.Hour).Sub(now)
	}
	if retryAfter < time.Minute {
		retryAfter = time.Minute
	}
	s.log.Info("generation rejected by rate limit", "user", userID, "used", used, "limit", s.limit)
	return &domain.RateLimitError{Limit: s.limit, RetryAfter: retryAfter}
}

// record записывает обращение к модели. Ошибку записи нельзя возвращать
// пользователю: результат генерации уже получен, а сбой журнала – внутренняя
// проблема (она попадает в лог).
//
// Запись выполняется с отдельным контекстом: при истёкшем тайм-ауте ожидания
// модели исходный контекст уже отменён, и INSERT не выполнился бы.
func (s *GenerationService) record(ctx context.Context, userID int64, status string, attempts int) {
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()

	if err := s.requests.Create(recordCtx, userID, status, attempts); err != nil {
		s.log.Error("cannot record generation request", "user", userID, "status", status,
			"attempts", attempts, "err", err)
	}
}
