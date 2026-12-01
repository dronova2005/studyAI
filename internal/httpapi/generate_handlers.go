package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"studyai/internal/domain"
	"studyai/internal/service"
)

// generateHandler обслуживает POST /api/generate (FR-07, FR-08).
type generateHandler struct {
	svc *service.GenerationService
	log *slog.Logger
}

// newGenerateHandler создаёт обработчик генерации.
func newGenerateHandler(svc *service.GenerationService, log *slog.Logger) *generateHandler {
	return &generateHandler{svc: svc, log: log}
}

// generate обрабатывает POST /api/generate.
//
// Обработчик только преобразует JSON в параметры и обратно: проверка правил,
// работа с моделью и учёт лимита находятся в сервисе.
func (h *generateHandler) generate(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		writeError(c, h.log, domain.ErrUnauthorized)
		return
	}

	var req generateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, h.log, err)
		return
	}

	params, err := req.params()
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	result, err := h.svc.Generate(c.Request.Context(), userID, params)
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	c.JSON(http.StatusOK, generateResponse{
		Topic:         result.Params.Topic,
		Level:         result.Params.Level,
		Type:          result.Params.Type,
		QuestionCount: result.Params.QuestionCount,
		Content:       result.Content.JSON,
		Attempts:      result.Attempts,
		Remaining:     result.Remaining,
	})
}
