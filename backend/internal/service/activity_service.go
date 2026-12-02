package service

import (
	"context"

	"kanban/internal/models"
	"kanban/internal/repository"
	"kanban/internal/ws"
)

// ActivityRecorder is the seam the other services use to append to a board's
// audit trail. Recording is best effort: a failure to log an activity must never
// fail the user's actual change.
type ActivityRecorder interface {
	Record(ctx context.Context, boardID, actorID uint, action, entityType string, entityID uint, summary string)
}

// Activity actions. Kept short because they double as the UI's event key.
const (
	ActionTaskCreated   = "task.created"
	ActionTaskUpdated   = "task.updated"
	ActionTaskMoved     = "task.moved"
	ActionTaskDeleted   = "task.deleted"
	ActionColumnCreated = "column.created"
	ActionColumnUpdated = "column.updated"
	ActionColumnMoved   = "column.moved"
	ActionColumnDeleted = "column.deleted"
	ActionMemberAdded   = "member.added"
	ActionMemberRole    = "member.role_changed"
	ActionMemberRemoved = "member.removed"
	ActionMemberLeft    = "member.left"
	ActionBoardUpdated  = "board.updated"
	entityBoard         = "board"
	entityTask          = "task"
	entityColumn        = "column"
	entityMember        = "member"
)

type ActivityService struct {
	activities repository.ActivityRepository
	boards     repository.BoardRepository
	events     Broadcaster
}

func NewActivityService(activities repository.ActivityRepository, boards repository.BoardRepository, events Broadcaster) *ActivityService {
	return &ActivityService{activities: activities, boards: boards, events: events}
}

// Record appends an entry and pushes it to the board room. Errors are swallowed
// on purpose: the mutation that triggered the log already succeeded.
func (s *ActivityService) Record(ctx context.Context, boardID, actorID uint, action, entityType string, entityID uint, summary string) {
	if s == nil || s.activities == nil || boardID == 0 {
		return
	}

	activity := &models.Activity{
		BoardID:    boardID,
		ActorID:    actorID,
		Action:     action,
		EntityType: entityType,
		EntityID:   entityID,
		Summary:    truncateSummary(summary),
	}
	if err := s.activities.Create(ctx, activity); err != nil {
		return
	}

	broadcast(s.events, boardID, ws.EventActivity, activity, actorID)
}

// List returns the newest activities of a board to any member of that board.
func (s *ActivityService) List(ctx context.Context, userID, boardID uint, limit int) ([]models.Activity, error) {
	if _, err := requireMember(ctx, s.boards, boardID, userID); err != nil {
		return nil, err
	}
	return s.activities.ListByBoard(ctx, boardID, limit)
}

func truncateSummary(summary string) string {
	const max = 200
	runes := []rune(summary)
	if len(runes) <= max {
		return summary
	}
	return string(runes[:max])
}

// recordActivity is the nil-safe helper used by the other services.
func recordActivity(recorder ActivityRecorder, ctx context.Context, boardID, actorID uint, action, entityType string, entityID uint, summary string) {
	if recorder == nil {
		return
	}
	recorder.Record(ctx, boardID, actorID, action, entityType, entityID, summary)
}
