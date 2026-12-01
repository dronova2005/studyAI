// Package domain содержит модели предметной области StudyAI и общие ошибки.
//
// Пакет не зависит ни от одного другого пакета проекта: слои service и
// repository зависят от domain, но не наоборот (подраздел 2.13).
package domain

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// Общие ошибки предметной области. Верхние слои проверяют их через errors.Is,
// поэтому транспортный слой не зависит от конкретного источника ошибки
// (таблица 42, файл httpapi/errors.go).
var (
	// ErrNotFound – запись не найдена или принадлежит другому пользователю.
	ErrNotFound = errors.New("запись не найдена")
	// ErrDuplicate – нарушено ограничение уникальности (email или content_hash).
	ErrDuplicate = errors.New("запись уже существует")
	// ErrValidation – данные не прошли проверку предметных правил.
	ErrValidation = errors.New("недопустимые данные")
	// ErrInvalidCredentials – неверный адрес или пароль (одно сообщение на оба случая).
	ErrInvalidCredentials = errors.New("неверный адрес или пароль")
	// ErrUnauthorized – токен отсутствует, истёк или повреждён.
	ErrUnauthorized = errors.New("требуется авторизация")
	// ErrRateLimited – пользователь исчерпал лимит генераций за час.
	ErrRateLimited = errors.New("превышен лимит запросов")
	// ErrInvalidStructure – ответ модели не соответствует требуемой структуре.
	ErrInvalidStructure = errors.New("модель вернула ответ неверной структуры")
	// ErrLLMUnavailable – поставщик модели недоступен или вернул ошибку.
	ErrLLMUnavailable = errors.New("модель недоступна")
	// ErrLLMTimeout – истекло общее время ожидания ответа модели.
	ErrLLMTimeout = errors.New("истекло время ожидания ответа модели")
	// ErrLLMRateLimited – поставщик модели ограничил частоту обращений (HTTP 429).
	ErrLLMRateLimited = errors.New("поставщик модели ограничил частоту запросов")
)

// Статусы записи generation_requests (таблица 38).
const (
	StatusSuccess = "success"
	StatusFailed  = "failed"
)

// ValidationError уточняет ошибку ErrValidation: какое поле недопустимо и
// почему. Поле Field попадает в ответ REST API (таблица 42), чтобы клиент мог
// показать сообщение под конкретным полем формы.
type ValidationError struct {
	Field   string
	Message string
}

// Error реализует интерфейс error.
func (e *ValidationError) Error() string { return e.Message }

// Unwrap связывает ошибку с ErrValidation для errors.Is.
func (e *ValidationError) Unwrap() error { return ErrValidation }

// Invalid создаёт ошибку проверки конкретного поля.
func Invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}

// MessageError – ошибка с готовым для пользователя текстом. Нужна, чтобы
// конкретизировать сообщение (например, «адрес уже зарегистрирован»), не
// разбирая строку ошибки в транспортном слое.
type MessageError struct {
	Err     error
	Message string
}

// Error реализует интерфейс error.
func (e *MessageError) Error() string { return e.Message }

// Unwrap позволяет проверить исходную ошибку через errors.Is.
func (e *MessageError) Unwrap() error { return e.Err }

// Wrap добавляет к доменной ошибке понятное пользователю сообщение.
func Wrap(err error, message string) error {
	return &MessageError{Err: err, Message: message}
}

// RateLimitError содержит причину отказа и время до освобождения лимита:
// клиент показывает его в сообщении «следующая попытка через N минут».
type RateLimitError struct {
	Limit      int
	RetryAfter time.Duration
}

// Error реализует интерфейс error.
func (e *RateLimitError) Error() string {
	return fmt.Sprintf(
		"лимит %d генераций в час исчерпан, следующая попытка доступна через %d мин",
		e.Limit, e.RetryAfterMinutes(),
	)
}

// Unwrap связывает ошибку с ErrRateLimited для errors.Is.
func (e *RateLimitError) Unwrap() error { return ErrRateLimited }

// RetryAfterMinutes возвращает время до освобождения лимита в минутах,
// округлённое вверх и не меньше одной минуты.
func (e *RateLimitError) RetryAfterMinutes() int {
	if e.RetryAfter <= 0 {
		return 1
	}
	return int(math.Max(1, math.Ceil(e.RetryAfter.Minutes())))
}
