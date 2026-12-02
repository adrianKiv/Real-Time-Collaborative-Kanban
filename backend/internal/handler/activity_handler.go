package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"kanban/internal/middleware"
	"kanban/internal/service"
	"kanban/internal/utils"
)

type ActivityHandler struct {
	activities *service.ActivityService
}

func NewActivityHandler(activities *service.ActivityService) *ActivityHandler {
	return &ActivityHandler{activities: activities}
}

// GET /api/boards/:id/activities?limit=50
func (h *ActivityHandler) List(c *gin.Context) {
	boardID, ok := paramID(c, "id")
	if !ok {
		return
	}

	limit := 50
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			utils.Fail(c, 400, "limit must be a positive integer")
			return
		}
		limit = parsed
	}

	activities, err := h.activities.List(c.Request.Context(), middleware.UserID(c), boardID, limit)
	if err != nil {
		respondServiceError(c, err)
		return
	}

	utils.OK(c, gin.H{"activities": activities})
}
