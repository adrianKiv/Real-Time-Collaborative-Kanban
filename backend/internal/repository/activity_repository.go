package repository

import (
	"context"

	"gorm.io/gorm"

	"kanban/internal/models"
)

type ActivityRepository interface {
	Create(ctx context.Context, activity *models.Activity) error
	ListByBoard(ctx context.Context, boardID uint, limit int) ([]models.Activity, error)
}

type activityRepository struct {
	db *gorm.DB
}

func NewActivityRepository(db *gorm.DB) ActivityRepository {
	return &activityRepository{db: db}
}

func (r *activityRepository) Create(ctx context.Context, activity *models.Activity) error {
	return r.db.WithContext(ctx).Create(activity).Error
}

// ListByBoard returns the newest entries first, with the actor preloaded so the
// UI can render a name without a second request.
func (r *activityRepository) ListByBoard(ctx context.Context, boardID uint, limit int) ([]models.Activity, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var activities []models.Activity
	err := r.db.WithContext(ctx).
		Preload("Actor").
		Where("board_id = ?", boardID).
		Order("id DESC").
		Limit(limit).
		Find(&activities).Error
	if err != nil {
		return nil, err
	}
	return activities, nil
}
