package service

import (
	"context"
	"errors"
	"strings"

	"kanban/internal/models"
	"kanban/internal/repository"
	"kanban/internal/ws"
)

type CreateBoardInput struct {
	Title       string
	Description string
}

type BoardService struct {
	boards   repository.BoardRepository
	users    repository.UserRepository
	events   Broadcaster
	recorder ActivityRecorder
}

func NewBoardService(boards repository.BoardRepository, users repository.UserRepository, events Broadcaster) *BoardService {
	return &BoardService{boards: boards, users: users, events: events}
}

// WithRecorder enables the board activity trail for this service.
func (s *BoardService) WithRecorder(recorder ActivityRecorder) *BoardService {
	s.recorder = recorder
	return s
}

// List returns every board the user belongs to.
func (s *BoardService) List(ctx context.Context, userID uint, page repository.BoardPage) ([]models.Board, error) {
	return s.boards.ListForUser(ctx, userID, page)
}

// Create builds a board with an admin membership and the default columns.
func (s *BoardService) Create(ctx context.Context, userID uint, in CreateBoardInput) (*models.Board, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, ErrTitleRequired
	}

	board := &models.Board{
		Title:       title,
		Description: strings.TrimSpace(in.Description),
		OwnerID:     userID,
	}
	if err := s.boards.CreateWithDefaults(ctx, board); err != nil {
		return nil, err
	}

	// Reload so the response carries the owner and fully shaped columns.
	detail, err := s.boards.FindDetail(ctx, board.ID)
	if err != nil {
		return nil, err
	}
	return detail, nil
}

// Get returns board details (members, ordered columns, ordered tasks).
func (s *BoardService) Get(ctx context.Context, userID, boardID uint) (*models.Board, error) {
	if _, err := requireMember(ctx, s.boards, boardID, userID); err != nil {
		return nil, err
	}
	board, err := s.boards.FindDetail(ctx, boardID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrBoardNotFound
		}
		return nil, err
	}
	return board, nil
}

// Update changes a board's title and description. Only board admins may edit it.
func (s *BoardService) Update(ctx context.Context, userID, boardID uint, in CreateBoardInput) (*models.Board, error) {
	if _, err := requireBoardAdmin(ctx, s.boards, boardID, userID); err != nil {
		return nil, err
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, ErrTitleRequired
	}
	if err := s.boards.UpdateDetails(ctx, boardID, title, strings.TrimSpace(in.Description)); err != nil {
		return nil, err
	}

	board, err := s.boards.FindDetail(ctx, boardID)
	if err != nil {
		return nil, err
	}
	broadcast(s.events, boardID, ws.EventBoardUpdated, board, userID)
	return board, nil
}

// Delete removes a board and its dependent members, columns, and tasks.
func (s *BoardService) Delete(ctx context.Context, userID, boardID uint) error {
	if _, err := requireBoardAdmin(ctx, s.boards, boardID, userID); err != nil {
		return err
	}
	if err := s.boards.Delete(ctx, boardID); err != nil {
		return err
	}
	broadcast(s.events, boardID, ws.EventBoardDeleted, map[string]uint{"id": boardID}, userID)
	return nil
}

// AddMember invites an existing user (by email) as a plain member. Admin only.
func (s *BoardService) AddMember(ctx context.Context, userID, boardID uint, email string) (*models.BoardMember, error) {
	if _, err := requireBoardAdmin(ctx, s.boards, boardID, userID); err != nil {
		return nil, err
	}

	user, err := s.users.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrMemberNotFound
		}
		return nil, err
	}

	if _, err := s.boards.FindMember(ctx, boardID, user.ID); err == nil {
		return nil, ErrAlreadyMember
	} else if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}

	member := &models.BoardMember{BoardID: boardID, UserID: user.ID, Role: models.RoleMember}
	if err := s.boards.AddMember(ctx, member); err != nil {
		return nil, err
	}
	member.User = *user

	broadcast(s.events, boardID, ws.EventMemberAdded, member, userID)
	recordActivity(s.recorder, ctx, boardID, userID, ActionMemberAdded, entityMember, member.UserID, user.Email)

	return member, nil
}

// UpdateMemberRole promotes or demotes an existing member. Admin only, and the
// board must keep at least one admin.
func (s *BoardService) UpdateMemberRole(ctx context.Context, actorID, boardID, targetUserID uint, role string) (*models.BoardMember, error) {
	if _, err := requireBoardAdmin(ctx, s.boards, boardID, actorID); err != nil {
		return nil, err
	}

	role = strings.ToLower(strings.TrimSpace(role))
	if role != models.RoleAdmin && role != models.RoleMember {
		return nil, ErrInvalidRole
	}

	member, err := s.boards.FindMember(ctx, boardID, targetUserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrBoardMemberNotFound
		}
		return nil, err
	}

	if member.Role == role {
		return s.memberWithUser(ctx, member)
	}

	if member.Role == models.RoleAdmin && role == models.RoleMember {
		admins, err := s.boards.CountAdmins(ctx, boardID)
		if err != nil {
			return nil, err
		}
		if admins <= 1 {
			return nil, ErrLastAdmin
		}
	}

	if err := s.boards.UpdateMemberRole(ctx, boardID, targetUserID, role); err != nil {
		return nil, err
	}
	member.Role = role

	updated, err := s.memberWithUser(ctx, member)
	if err != nil {
		return nil, err
	}
	broadcast(s.events, boardID, ws.EventMemberUpdated, updated, actorID)
	recordActivity(s.recorder, ctx, boardID, actorID, ActionMemberRole, entityMember, updated.UserID,
		updated.User.Email+" → "+updated.Role)
	return updated, nil
}

// RemoveMember lets an admin remove somebody else, or any member remove
// themselves (leave the board). The last admin cannot be removed.
func (s *BoardService) RemoveMember(ctx context.Context, actorID, boardID, targetUserID uint) error {
	actor, err := requireMember(ctx, s.boards, boardID, actorID)
	if err != nil {
		return err
	}
	if actorID != targetUserID && actor.Role != models.RoleAdmin {
		return ErrNotBoardAdmin
	}

	member, err := s.boards.FindMember(ctx, boardID, targetUserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrBoardMemberNotFound
		}
		return err
	}

	if member.Role == models.RoleAdmin {
		admins, err := s.boards.CountAdmins(ctx, boardID)
		if err != nil {
			return err
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}

	if err := s.boards.RemoveMember(ctx, boardID, targetUserID); err != nil {
		return err
	}
	broadcast(s.events, boardID, ws.EventMemberRemoved, map[string]uint{
		"board_id": boardID,
		"user_id":  targetUserID,
	}, actorID)

	action := ActionMemberRemoved
	if actorID == targetUserID {
		action = ActionMemberLeft
	}
	recordActivity(s.recorder, ctx, boardID, actorID, action, entityMember, targetUserID, "")
	return nil
}

// memberWithUser attaches the user record so the payload matches MEMBER_ADDED.
func (s *BoardService) memberWithUser(ctx context.Context, member *models.BoardMember) (*models.BoardMember, error) {
	user, err := s.users.FindByID(ctx, member.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrBoardMemberNotFound
		}
		return nil, err
	}
	member.User = *user
	return member, nil
}
