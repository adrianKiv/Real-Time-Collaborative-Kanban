package repository

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"kanban/internal/models"
)

// defaultColumns are created for every new board.
var defaultColumns = []struct {
	Title    string
	Position float64
}{
	{Title: "To Do", Position: 1000},
	{Title: "In Progress", Position: 2000},
	{Title: "Done", Position: 3000},
}

type BoardRepository interface {
	// CreateWithDefaults creates the board, its admin membership and the
	// three default columns inside a single transaction.
	CreateWithDefaults(ctx context.Context, board *models.Board) error
	AddMember(ctx context.Context, member *models.BoardMember) error
	UpdateMemberRole(ctx context.Context, boardID, userID uint, role string) error
	RemoveMember(ctx context.Context, boardID, userID uint) error
	CountAdmins(ctx context.Context, boardID uint) (int64, error)
	FindMember(ctx context.Context, boardID, userID uint) (*models.BoardMember, error)
	Exists(ctx context.Context, boardID uint) (bool, error)
	ListForUser(ctx context.Context, userID uint, page BoardPage) ([]models.Board, error)
	FindDetail(ctx context.Context, boardID uint) (*models.Board, error)
	UpdateDetails(ctx context.Context, boardID uint, title, description string) error
	Delete(ctx context.Context, boardID uint) error
}

type boardRepository struct {
	db *gorm.DB
}

func NewBoardRepository(db *gorm.DB) BoardRepository {
	return &boardRepository{db: db}
}

func (r *boardRepository) CreateWithDefaults(ctx context.Context, board *models.Board) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(board).Error; err != nil {
			return err
		}

		member := &models.BoardMember{BoardID: board.ID, UserID: board.OwnerID, Role: models.RoleAdmin}
		if err := tx.Create(member).Error; err != nil {
			return err
		}

		columns := make([]models.Column, 0, len(defaultColumns))
		for _, dc := range defaultColumns {
			columns = append(columns, models.Column{BoardID: board.ID, Title: dc.Title, Position: dc.Position})
		}
		if err := tx.Create(&columns).Error; err != nil {
			return err
		}

		board.Members = []models.BoardMember{*member}
		board.Columns = columns
		return nil
	})
}

func (r *boardRepository) AddMember(ctx context.Context, member *models.BoardMember) error {
	return r.db.WithContext(ctx).Create(member).Error
}

func (r *boardRepository) UpdateMemberRole(ctx context.Context, boardID, userID uint, role string) error {
	return r.db.WithContext(ctx).
		Model(&models.BoardMember{}).
		Where("board_id = ? AND user_id = ?", boardID, userID).
		Update("role", role).Error
}

func (r *boardRepository) RemoveMember(ctx context.Context, boardID, userID uint) error {
	return r.db.WithContext(ctx).
		Where("board_id = ? AND user_id = ?", boardID, userID).
		Delete(&models.BoardMember{}).Error
}

func (r *boardRepository) CountAdmins(ctx context.Context, boardID uint) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).
		Model(&models.BoardMember{}).
		Where("board_id = ? AND role = ?", boardID, models.RoleAdmin).
		Count(&count).Error
	return count, err
}

func (r *boardRepository) FindMember(ctx context.Context, boardID, userID uint) (*models.BoardMember, error) {
	var member models.BoardMember
	err := r.db.WithContext(ctx).
		Where("board_id = ? AND user_id = ?", boardID, userID).
		First(&member).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &member, nil
}

func (r *boardRepository) Exists(ctx context.Context, boardID uint) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Board{}).Where("id = ?", boardID).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *boardRepository) ListForUser(ctx context.Context, userID uint, page BoardPage) ([]models.Board, error) {
	boards := make([]models.Board, 0)

	query := r.db.WithContext(ctx).
		Model(&models.Board{}).
		Joins("JOIN board_members ON board_members.board_id = boards.id").
		Where("board_members.user_id = ?", userID)

	// Keyset walk: strictly older than the cursor, in the same order the query
	// sorts by. The tie-breaker keeps boards created in the same instant from
	// being skipped or repeated.
	if page.After != nil {
		query = query.Where(
			"(boards.created_at, boards.id) < (?, ?)",
			time.Unix(0, page.After.CreatedAtUnix).UTC(),
			page.After.ID,
		)
	}

	query = query.Order("boards.created_at DESC, boards.id DESC")
	if page.Limit > 0 {
		query = query.Limit(page.Limit)
	}

	if err := query.Find(&boards).Error; err != nil {
		return nil, err
	}

	boardIDs := make([]uint, len(boards))
	for i := range boards {
		boardIDs[i] = boards[i].ID
	}
	if len(boardIDs) == 0 {
		return boards, nil
	}

	type boardCount struct {
		BoardID uint
		Count   int64
	}
	memberCounts := make([]boardCount, 0)
	if err := r.db.WithContext(ctx).
		Model(&models.BoardMember{}).
		Select("board_id, COUNT(*) AS count").
		Where("board_id IN ?", boardIDs).
		Group("board_id").
		Scan(&memberCounts).Error; err != nil {
		return nil, err
	}
	columnCounts := make([]boardCount, 0)
	if err := r.db.WithContext(ctx).
		Model(&models.Column{}).
		Select("board_id, COUNT(*) AS count").
		Where("board_id IN ?", boardIDs).
		Group("board_id").
		Scan(&columnCounts).Error; err != nil {
		return nil, err
	}

	membersByBoard := make(map[uint]int64, len(memberCounts))
	for _, count := range memberCounts {
		membersByBoard[count.BoardID] = count.Count
	}
	columnsByBoard := make(map[uint]int64, len(columnCounts))
	for _, count := range columnCounts {
		columnsByBoard[count.BoardID] = count.Count
	}
	for i := range boards {
		boards[i].Members = []models.BoardMember{}
		boards[i].Columns = []models.Column{}
		boards[i].MemberCount = membersByBoard[boards[i].ID]
		boards[i].ColumnCount = columnsByBoard[boards[i].ID]
	}
	return boards, nil
}

func (r *boardRepository) FindDetail(ctx context.Context, boardID uint) (*models.Board, error) {
	var board models.Board
	err := r.db.WithContext(ctx).
		Preload("Owner").
		Preload("Members", func(db *gorm.DB) *gorm.DB { return db.Order("user_id ASC") }).
		Preload("Members.User").
		Preload("Columns", func(db *gorm.DB) *gorm.DB { return db.Order("position ASC, id ASC") }).
		Preload("Columns.Tasks", func(db *gorm.DB) *gorm.DB { return db.Order("position ASC, id ASC") }).
		Preload("Columns.Tasks.Assignee").
		First(&board, boardID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	// Always emit arrays (never omitted/null) so clients can iterate safely.
	if board.Members == nil {
		board.Members = []models.BoardMember{}
	}
	if board.Columns == nil {
		board.Columns = []models.Column{}
	}
	for i := range board.Columns {
		if board.Columns[i].Tasks == nil {
			board.Columns[i].Tasks = []models.Task{}
		}
	}

	return &board, nil
}

func (r *boardRepository) UpdateDetails(ctx context.Context, boardID uint, title, description string) error {
	return r.db.WithContext(ctx).
		Model(&models.Board{}).
		Where("id = ?", boardID).
		Updates(map[string]any{"title": title, "description": description}).Error
}

func (r *boardRepository) Delete(ctx context.Context, boardID uint) error {
	return r.db.WithContext(ctx).Delete(&models.Board{}, boardID).Error
}
