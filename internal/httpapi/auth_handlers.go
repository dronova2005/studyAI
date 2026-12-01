package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"studyai/internal/auth"
	"studyai/internal/config"
	"studyai/internal/domain"
	"studyai/internal/service"
)

// authHandler обслуживает конечные точки /api/auth/* (FR-01, FR-02).
type authHandler struct {
	svc    *service.AuthService
	tokens *auth.TokenManager
	cfg    config.Config
	log    *slog.Logger
}

// newAuthHandler создаёт обработчики аутентификации.
func newAuthHandler(svc *service.AuthService, tokens *auth.TokenManager, cfg config.Config, log *slog.Logger) *authHandler {
	return &authHandler{svc: svc, tokens: tokens, cfg: cfg, log: log}
}

// register обрабатывает POST /api/auth/register: создаёт учётную запись и
// сразу выдаёт cookie с токеном, чтобы клиенту не нужно было входить повторно.
func (h *authHandler) register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, h.log, err)
		return
	}

	user, token, err := h.svc.Register(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	h.setTokenCookie(c, token)
	c.JSON(http.StatusCreated, authResponse{User: newUserResponse(user)})
}

// login обрабатывает POST /api/auth/login.
func (h *authHandler) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, h.log, err)
		return
	}

	user, token, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	h.setTokenCookie(c, token)
	c.JSON(http.StatusOK, authResponse{User: newUserResponse(user)})
}

// logout обрабатывает POST /api/auth/logout: удаляет cookie с токеном.
// Сервер не хранит сеансы, поэтому достаточно удалить cookie на клиенте.
func (h *authHandler) logout(c *gin.Context) {
	h.clearTokenCookie(c)
	c.Status(http.StatusNoContent)
}

// me обрабатывает GET /api/auth/me: возвращает текущего пользователя.
// Клиент вызывает её при загрузке страницы, чтобы проверить сеанс (S1–S4).
func (h *authHandler) me(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		writeError(c, h.log, domain.ErrUnauthorized)
		return
	}

	user, err := h.svc.CurrentUser(c.Request.Context(), userID)
	if err != nil {
		writeError(c, h.log, err)
		return
	}
	c.JSON(http.StatusOK, authResponse{User: newUserResponse(user)})
}

// setTokenCookie выставляет cookie с токеном.
//
// Атрибут Secure включается настройкой COOKIE_SECURE: при разработке сервер
// работает по HTTP, и с флагом Secure браузер не отправил бы cookie обратно
// (ошибка из таблицы 45).
func (h *authHandler) setTokenCookie(c *gin.Context, token string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(
		CookieName,
		token,
		int(h.tokens.TTL().Seconds()),
		"/",
		"",
		h.cfg.CookieSecure,
		true, // HttpOnly: токен недоступен коду страницы
	)
}

// clearTokenCookie удаляет cookie с токеном.
func (h *authHandler) clearTokenCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(CookieName, "", -1, "/", "", h.cfg.CookieSecure, true)
}
