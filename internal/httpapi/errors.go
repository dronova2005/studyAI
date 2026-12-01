package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"studyai/internal/domain"
)

// Коды ошибок в ответах API (таблица 42). Они не зависят от текста сообщения,
// поэтому клиент может различать ситуации, не разбирая русский текст.
const (
	codeValidation         = "validation_error"
	codeInvalidCredentials = "invalid_credentials"
	codeUnauthorized       = "unauthorized"
	codeNotFound           = "not_found"
	codeDuplicate          = "duplicate"
	codeRateLimited        = "rate_limited"
	codeInvalidStructure   = "invalid_structure"
	codeLLMUnavailable     = "llm_unavailable"
	codeLLMTimeout         = "llm_timeout"
	codeInternal           = "internal_error"
)

// errorResponse – единый формат ошибки REST API.
//
// Поле Field заполняется только для ошибок проверки (клиент показывает
// сообщение под соответствующим полем формы), RetryAfterMin – только для
// отказа по лимиту.
type errorResponse struct {
	Error         string `json:"error"`
	Message       string `json:"message"`
	Field         string `json:"field,omitempty"`
	RetryAfterMin int    `json:"retry_after_min,omitempty"`
}

// writeError преобразует ошибку любого слоя в HTTP-ответ по таблице 42.
//
// Подробности внутренних ошибок не выводятся клиенту: они попадают только в
// журнал (NFR-03, NFR-06).
func writeError(c *gin.Context, log *slog.Logger, err error) {
	status, body := errorBody(err)
	if status >= http.StatusInternalServerError {
		log.Error("request failed",
			"status", status, "code", body.Error, "err", err,
			"method", c.Request.Method, "path", c.Request.URL.Path)
	}
	c.JSON(status, body)
}

// errorBody определяет HTTP-код, код ошибки и сообщение.
func errorBody(err error) (int, errorResponse) {
	var validationErr *domain.ValidationError
	var rateLimitErr *domain.RateLimitError

	switch {
	case errors.As(err, &validationErr):
		return http.StatusBadRequest, errorResponse{
			Error:   codeValidation,
			Message: validationErr.Message,
			Field:   validationErr.Field,
		}
	case errors.As(err, &rateLimitErr):
		return http.StatusTooManyRequests, errorResponse{
			Error:         codeRateLimited,
			Message:       rateLimitErr.Error(),
			RetryAfterMin: rateLimitErr.RetryAfterMinutes(),
		}
	case errors.Is(err, domain.ErrInvalidCredentials):
		return http.StatusUnauthorized, errorResponse{
			Error:   codeInvalidCredentials,
			Message: "неверный адрес или пароль",
		}
	case errors.Is(err, domain.ErrUnauthorized):
		return http.StatusUnauthorized, errorResponse{
			Error:   codeUnauthorized,
			Message: "требуется вход в систему",
		}
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, errorResponse{
			Error:   codeNotFound,
			Message: messageFor(err, "материал не найден"),
		}
	case errors.Is(err, domain.ErrDuplicate):
		return http.StatusConflict, errorResponse{
			Error:   codeDuplicate,
			Message: messageFor(err, "запись уже существует"),
		}
	case errors.Is(err, domain.ErrInvalidStructure):
		return http.StatusBadGateway, errorResponse{
			Error:   codeInvalidStructure,
			Message: messageFor(err, "модель вернула ответ неверной структуры, попробуйте повторить запрос"),
		}
	case errors.Is(err, domain.ErrLLMTimeout):
		return http.StatusGatewayTimeout, errorResponse{
			Error:   codeLLMTimeout,
			Message: messageFor(err, "истекло время ожидания ответа модели, попробуйте позже"),
		}
	case errors.Is(err, domain.ErrLLMRateLimited), errors.Is(err, domain.ErrLLMUnavailable):
		return http.StatusServiceUnavailable, errorResponse{
			Error:   codeLLMUnavailable,
			Message: messageFor(err, "модель временно недоступна, попробуйте позже"),
		}
	case errors.Is(err, domain.ErrValidation):
		return http.StatusBadRequest, errorResponse{
			Error:   codeValidation,
			Message: messageFor(err, "недопустимые данные запроса"),
		}
	default:
		return http.StatusInternalServerError, errorResponse{
			Error:   codeInternal,
			Message: "внутренняя ошибка сервера",
		}
	}
}

// messageFor возвращает готовый для пользователя текст ошибки, если он задан
// через domain.Wrap, иначе – общее сообщение для этого вида ошибки.
func messageFor(err error, fallback string) string {
	var messageErr *domain.MessageError
	if errors.As(err, &messageErr) && messageErr.Message != "" {
		return messageErr.Message
	}
	return fallback
}

// writeBindingError отвечает на ошибку разбора тела запроса. Подробность
// (какое именно поле не разобралось) остаётся в журнале: клиенту она ничего
// не даёт, потому что он уже прислал неверный JSON.
func writeBindingError(c *gin.Context, log *slog.Logger, err error) {
	log.Warn("invalid request body",
		"path", c.Request.URL.Path, "method", c.Request.Method, "err", err)
	writeError(c, log, domain.Invalid("", "проверьте тело запроса: ожидается корректный JSON"))
}
