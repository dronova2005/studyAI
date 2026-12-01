package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"studyai/internal/auth"
	"studyai/internal/domain"
)

// CookieName – имя cookie с токеном. Cookie выставляется с флагом HttpOnly,
// поэтому код на странице не может её прочитать: это защищает токен от
// кражи через XSS (NFR-04).
const CookieName = "studyai_token"

// Ключи контекста запроса, в которые middleware кладёт данные пользователя.
const (
	contextUserIDKey = "studyai.user_id"
	contextEmailKey  = "studyai.user_email"
)

// middleware – общие обработчики Gin: журнал, перехват аварий, проверка токена.
type middleware struct {
	tokens *auth.TokenManager
	log    *slog.Logger
}

// requestLogger пишет в журнал строку на каждый запрос: метод, путь, код
// ответа и длительность (NFR-06).
func requestLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		attrs := []any{
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if c.Writer.Status() >= http.StatusInternalServerError {
			log.Error("http request", attrs...)
			return
		}
		log.Info("http request", attrs...)
	}
}

// recoverPanic перехватывает аварию в обработчике, записывает её со стеком в
// журнал и возвращает клиенту 500 вместо обрыва соединения (NFR-03).
func recoverPanic(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			log.Error("panic recovered",
				"panic", fmt.Sprint(recovered),
				"method", c.Request.Method,
				"path", c.Request.URL.Path,
				"stack", string(debug.Stack()),
			)
			if c.Writer.Written() {
				c.Abort()
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, errorResponse{
				Error:   codeInternal,
				Message: "внутренняя ошибка сервера",
			})
		}()
		c.Next()
	}
}

// requireAuth проверяет токен и помещает идентификатор пользователя в контекст.
//
// Токен читается из cookie (браузер) или из заголовка Authorization: Bearer
// (Postman, тесты и другие клиенты).
func (m *middleware) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := m.tokenFromRequest(c)
		if raw == "" {
			c.Abort()
			writeError(c, m.log, domain.ErrUnauthorized)
			return
		}

		claims, err := m.tokens.Parse(raw)
		if err != nil {
			m.log.Warn("invalid token", "path", c.Request.URL.Path, "err", err)
			c.Abort()
			writeError(c, m.log, domain.ErrUnauthorized)
			return
		}

		c.Set(contextUserIDKey, claims.UserID)
		c.Set(contextEmailKey, claims.Email)
		c.Next()
	}
}

// tokenFromRequest возвращает токен из cookie или заголовка Authorization.
func (m *middleware) tokenFromRequest(c *gin.Context) string {
	if cookie, err := c.Cookie(CookieName); err == nil && cookie != "" {
		return cookie
	}
	const prefix = "Bearer "
	header := c.GetHeader("Authorization")
	if strings.HasPrefix(header, prefix) {
		return strings.TrimSpace(strings.TrimPrefix(header, prefix))
	}
	return ""
}

// currentUserID возвращает идентификатор пользователя, который положил
// requireAuth. Обработчики вызывают его только на защищённых маршрутах.
func currentUserID(c *gin.Context) (int64, bool) {
	value, exists := c.Get(contextUserIDKey)
	if !exists {
		return 0, false
	}
	userID, ok := value.(int64)
	if !ok || userID <= 0 {
		return 0, false
	}
	return userID, true
}
