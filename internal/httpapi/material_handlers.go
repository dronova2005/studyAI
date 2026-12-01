package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"studyai/internal/domain"
	"studyai/internal/service"
)

// materialHandler обслуживает конечные точки /api/materials (FR-10 – FR-13).
type materialHandler struct {
	svc *service.MaterialService
	log *slog.Logger
}

// newMaterialHandler создаёт обработчики материалов.
func newMaterialHandler(svc *service.MaterialService, log *slog.Logger) *materialHandler {
	return &materialHandler{svc: svc, log: log}
}

// save обрабатывает POST /api/materials: сохраняет материал с защитой от дублей.
func (h *materialHandler) save(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		writeError(c, h.log, domain.ErrUnauthorized)
		return
	}

	var req saveMaterialRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindingError(c, h.log, err)
		return
	}

	material, err := h.svc.Save(c.Request.Context(), userID, req.params(), req.Content)
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	c.JSON(http.StatusCreated, newMaterialResponse(material))
}

// list обрабатывает GET /api/materials: список с фильтрами и поиском.
//
// Параметры запроса необязательны: пустое значение отключает условие.
func (h *materialHandler) list(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		writeError(c, h.log, domain.ErrUnauthorized)
		return
	}

	filter := domain.MaterialFilter{
		Type:  domain.ParseMaterialType(c.Query("type")),
		Level: domain.ParseLevel(c.Query("level")),
		Query: c.Query("q"),
	}

	items, err := h.svc.List(c.Request.Context(), userID, filter)
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	c.JSON(http.StatusOK, materialListResponse{Items: items, Total: len(items)})
}

// get обрабатывает GET /api/materials/:id.
func (h *materialHandler) get(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		writeError(c, h.log, domain.ErrUnauthorized)
		return
	}

	id, err := materialID(c)
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	material, err := h.svc.Get(c.Request.Context(), userID, id)
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	c.JSON(http.StatusOK, newMaterialResponse(material))
}

// delete обрабатывает DELETE /api/materials/:id.
func (h *materialHandler) delete(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		writeError(c, h.log, domain.ErrUnauthorized)
		return
	}

	id, err := materialID(c)
	if err != nil {
		writeError(c, h.log, err)
		return
	}

	if err := h.svc.Delete(c.Request.Context(), userID, id); err != nil {
		writeError(c, h.log, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// materialID разбирает идентификатор материала из пути.
func materialID(c *gin.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.Invalid("id", "некорректный идентификатор материала")
	}
	return id, nil
}
