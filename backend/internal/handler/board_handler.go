package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"kanban/internal/middleware"
	"kanban/internal/repository"
	"kanban/internal/service"
	"kanban/internal/utils"
)

const (
	defaultBoardPageSize = 50
	maxBoardPageSize     = 100
)

type BoardHandler struct {
	boards *service.BoardService
}

func NewBoardHandler(boards *service.BoardService) *BoardHandler {
	return &BoardHandler{boards: boards}
}

type createBoardRequest struct {
	Title       string `json:"title" binding:"required,max=160"`
	Description string `json:"description" binding:"omitempty,max=2000"`
}

type inviteMemberRequest struct {
	Email string `json:"email" binding:"required,email,max=190"`
}

// GET /api/boards?limit=50&cursor=...
func (h *BoardHandler) List(c *gin.Context) {
	page := repository.BoardPage{Limit: defaultBoardPageSize}

	if raw := c.Query("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit <= 0 {
			utils.Fail(c, http.StatusBadRequest, "limit must be a positive integer")
			return
		}
		if limit > maxBoardPageSize {
			limit = maxBoardPageSize
		}
		page.Limit = limit
	}

	if raw := c.Query("cursor"); raw != "" {
		createdAt, id, err := utils.DecodeCursor(raw)
		if err != nil {
			utils.Fail(c, http.StatusBadRequest, "invalid cursor")
			return
		}
		page.After = &repository.BoardCursor{CreatedAtUnix: createdAt.UnixNano(), ID: id}
	}

	boards, err := h.boards.List(c.Request.Context(), middleware.UserID(c), page)
	if err != nil {
		respondServiceError(c, err)
		return
	}

	// A full page means there is very likely another one; the client keeps
	// walking until it receives an empty list.
	nextCursor := ""
	if len(boards) == page.Limit {
		last := boards[len(boards)-1]
		nextCursor = utils.EncodeCursor(last.CreatedAt, last.ID)
	}

	utils.OK(c, gin.H{"boards": boards, "next_cursor": nextCursor})
}

// POST /api/boards
func (h *BoardHandler) Create(c *gin.Context) {
	var req createBoardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithDetails(c, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}

	board, err := h.boards.Create(c.Request.Context(), middleware.UserID(c), service.CreateBoardInput{
		Title:       req.Title,
		Description: req.Description,
	})
	if err != nil {
		respondServiceError(c, err)
		return
	}
	utils.Created(c, gin.H{"board": board})
}

// GET /api/boards/:id
func (h *BoardHandler) Get(c *gin.Context) {
	boardID, ok := paramID(c, "id")
	if !ok {
		return
	}

	board, err := h.boards.Get(c.Request.Context(), middleware.UserID(c), boardID)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	utils.OK(c, gin.H{"board": board})
}

// PUT /api/boards/:id
func (h *BoardHandler) Update(c *gin.Context) {
	boardID, ok := paramID(c, "id")
	if !ok {
		return
	}

	var req createBoardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithDetails(c, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}

	board, err := h.boards.Update(c.Request.Context(), middleware.UserID(c), boardID, service.CreateBoardInput{
		Title:       req.Title,
		Description: req.Description,
	})
	if err != nil {
		respondServiceError(c, err)
		return
	}
	utils.OK(c, gin.H{"board": board})
}

// DELETE /api/boards/:id
func (h *BoardHandler) Delete(c *gin.Context) {
	boardID, ok := paramID(c, "id")
	if !ok {
		return
	}

	if err := h.boards.Delete(c.Request.Context(), middleware.UserID(c), boardID); err != nil {
		respondServiceError(c, err)
		return
	}
	utils.OK(c, gin.H{"deleted_board_id": boardID})
}

// POST /api/boards/:id/members
func (h *BoardHandler) AddMember(c *gin.Context) {
	boardID, ok := paramID(c, "id")
	if !ok {
		return
	}

	var req inviteMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithDetails(c, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}

	member, err := h.boards.AddMember(c.Request.Context(), middleware.UserID(c), boardID, req.Email)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	utils.Created(c, gin.H{"member": member})
}

type updateMemberRoleRequest struct {
	Role string `json:"role" binding:"required,oneof=admin member"`
}

// PUT /api/boards/:id/members/:userId
func (h *BoardHandler) UpdateMemberRole(c *gin.Context) {
	boardID, ok := paramID(c, "id")
	if !ok {
		return
	}
	userID, ok := paramID(c, "userId")
	if !ok {
		return
	}

	var req updateMemberRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.FailWithDetails(c, http.StatusBadRequest, "invalid request body", err.Error())
		return
	}

	member, err := h.boards.UpdateMemberRole(c.Request.Context(), middleware.UserID(c), boardID, userID, req.Role)
	if err != nil {
		respondServiceError(c, err)
		return
	}
	utils.OK(c, gin.H{"member": member})
}

// DELETE /api/boards/:id/members/:userId — admins remove others, members leave.
func (h *BoardHandler) RemoveMember(c *gin.Context) {
	boardID, ok := paramID(c, "id")
	if !ok {
		return
	}
	userID, ok := paramID(c, "userId")
	if !ok {
		return
	}

	if err := h.boards.RemoveMember(c.Request.Context(), middleware.UserID(c), boardID, userID); err != nil {
		respondServiceError(c, err)
		return
	}
	utils.OK(c, gin.H{"removed_user_id": userID})
}
