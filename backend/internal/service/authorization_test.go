package service

import (
	"context"
	"errors"
	"testing"

	"kanban/internal/models"
	"kanban/internal/repository"
	"kanban/internal/ws"
)

// ---- fakes ---------------------------------------------------------------

type fakeUsers struct {
	byID    map[uint]*models.User
	byEmail map[string]*models.User
}

func newFakeUsers(users ...*models.User) *fakeUsers {
	f := &fakeUsers{byID: map[uint]*models.User{}, byEmail: map[string]*models.User{}}
	for _, u := range users {
		f.byID[u.ID] = u
		f.byEmail[u.Email] = u
	}
	return f
}

func (f *fakeUsers) Create(_ context.Context, user *models.User) error {
	f.byID[user.ID] = user
	f.byEmail[user.Email] = user
	return nil
}

func (f *fakeUsers) FindByEmail(_ context.Context, email string) (*models.User, error) {
	if u, ok := f.byEmail[email]; ok {
		return u, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeUsers) FindByID(_ context.Context, id uint) (*models.User, error) {
	if u, ok := f.byID[id]; ok {
		return u, nil
	}
	return nil, repository.ErrNotFound
}

type fakeBoards struct {
	boards  map[uint]*models.Board
	members map[uint]map[uint]*models.BoardMember
}

func newFakeBoards() *fakeBoards {
	return &fakeBoards{boards: map[uint]*models.Board{}, members: map[uint]map[uint]*models.BoardMember{}}
}

func (f *fakeBoards) addBoard(b *models.Board) {
	f.boards[b.ID] = b
	if f.members[b.ID] == nil {
		f.members[b.ID] = map[uint]*models.BoardMember{}
	}
}

func (f *fakeBoards) addMember(boardID, userID uint, role string) {
	if f.members[boardID] == nil {
		f.members[boardID] = map[uint]*models.BoardMember{}
	}
	f.members[boardID][userID] = &models.BoardMember{BoardID: boardID, UserID: userID, Role: role}
}

func (f *fakeBoards) CreateWithDefaults(_ context.Context, board *models.Board) error {
	f.addBoard(board)
	f.addMember(board.ID, board.OwnerID, models.RoleAdmin)
	return nil
}

func (f *fakeBoards) AddMember(_ context.Context, member *models.BoardMember) error {
	f.addMember(member.BoardID, member.UserID, member.Role)
	return nil
}

func (f *fakeBoards) FindMember(_ context.Context, boardID, userID uint) (*models.BoardMember, error) {
	if m, ok := f.members[boardID][userID]; ok {
		return m, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeBoards) UpdateMemberRole(_ context.Context, boardID, userID uint, role string) error {
	m, ok := f.members[boardID][userID]
	if !ok {
		return repository.ErrNotFound
	}
	m.Role = role
	return nil
}

func (f *fakeBoards) RemoveMember(_ context.Context, boardID, userID uint) error {
	if _, ok := f.members[boardID][userID]; !ok {
		return repository.ErrNotFound
	}
	delete(f.members[boardID], userID)
	return nil
}

func (f *fakeBoards) CountAdmins(_ context.Context, boardID uint) (int64, error) {
	var count int64
	for _, m := range f.members[boardID] {
		if m.Role == models.RoleAdmin {
			count++
		}
	}
	return count, nil
}

func (f *fakeBoards) Exists(_ context.Context, boardID uint) (bool, error) {
	_, ok := f.boards[boardID]
	return ok, nil
}

func (f *fakeBoards) ListForUser(_ context.Context, userID uint, page repository.BoardPage) ([]models.Board, error) {
	out := []models.Board{}
	for id, board := range f.boards {
		if _, ok := f.members[id][userID]; ok {
			out = append(out, *board)
		}
	}
	return out, nil
}

func (f *fakeBoards) FindDetail(_ context.Context, boardID uint) (*models.Board, error) {
	if b, ok := f.boards[boardID]; ok {
		return b, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeBoards) UpdateDetails(_ context.Context, boardID uint, title, description string) error {
	if b, ok := f.boards[boardID]; ok {
		b.Title = title
		b.Description = description
		return nil
	}
	return repository.ErrNotFound
}

func (f *fakeBoards) Delete(_ context.Context, boardID uint) error {
	delete(f.boards, boardID)
	return nil
}

type fakeColumns struct {
	byID map[uint]*models.Column
}

func (f *fakeColumns) Create(_ context.Context, column *models.Column) error {
	f.byID[column.ID] = column
	return nil
}

func (f *fakeColumns) FindByID(_ context.Context, id uint) (*models.Column, error) {
	if c, ok := f.byID[id]; ok {
		return c, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeColumns) NextPosition(_ context.Context, boardID uint) (float64, error) {
	return 1000, nil
}

func (f *fakeColumns) UpdateTitle(_ context.Context, id uint, title string) error {
	return nil
}

func (f *fakeColumns) UpdatePosition(_ context.Context, id uint, position float64) error {
	return nil
}

func (f *fakeColumns) Delete(_ context.Context, id uint) error {
	return nil
}

type fakeTasks struct {
	byID map[uint]*models.Task
}

func (f *fakeTasks) Create(_ context.Context, task *models.Task) error {
	f.byID[task.ID] = task
	return nil
}

func (f *fakeTasks) FindByID(_ context.Context, id uint) (*models.Task, error) {
	if t, ok := f.byID[id]; ok {
		return t, nil
	}
	return nil, repository.ErrNotFound
}

func (f *fakeTasks) NextPosition(_ context.Context, columnID uint) (float64, error) {
	return 1000, nil
}

func (f *fakeTasks) Update(_ context.Context, id uint, values map[string]any) error {
	t, ok := f.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	for key, value := range values {
		switch key {
		case "title":
			t.Title = value.(string)
		case "description":
			t.Description = value.(string)
		case "priority":
			t.Priority = value.(string)
		case "assignee_id":
			if value == nil {
				t.AssigneeID = nil
			} else {
				id := value.(uint)
				t.AssigneeID = &id
			}
		}
	}
	return nil
}

func (f *fakeTasks) Delete(_ context.Context, id uint) error {
	delete(f.byID, id)
	return nil
}

func (f *fakeTasks) Move(_ context.Context, id, toColumnID uint, position float64) error {
	t, ok := f.byID[id]
	if !ok {
		return repository.ErrNotFound
	}
	t.ColumnID = toColumnID
	t.Position = position
	return nil
}

type fakeEvents struct {
	events []ws.Event
}

func (f *fakeEvents) Broadcast(_ uint, evt ws.Event) {
	f.events = append(f.events, evt)
}

// ---- fixtures ------------------------------------------------------------

type fixture struct {
	users  *fakeUsers
	boards *fakeBoards
	cols   *fakeColumns
	tasks  *fakeTasks
	events *fakeEvents
}

// newFixture builds two boards:
//   - board 1: user 1 admin, user 2 member
//   - board 2: user 3 admin
//
// with one column per board and one task in board 1's column.
func newFixture() *fixture {
	users := newFakeUsers(
		&models.User{ID: 1, Name: "Admin", Email: "admin@example.com"},
		&models.User{ID: 2, Name: "Member", Email: "member@example.com"},
		&models.User{ID: 3, Name: "Outsider", Email: "outsider@example.com"},
	)

	boards := newFakeBoards()
	boards.addBoard(&models.Board{ID: 1, Title: "Board One", OwnerID: 1})
	boards.addMember(1, 1, models.RoleAdmin)
	boards.addMember(1, 2, models.RoleMember)
	boards.addBoard(&models.Board{ID: 2, Title: "Board Two", OwnerID: 3})
	boards.addMember(2, 3, models.RoleAdmin)

	cols := &fakeColumns{byID: map[uint]*models.Column{
		10: {ID: 10, BoardID: 1, Title: "To Do", Position: 1000},
		20: {ID: 20, BoardID: 2, Title: "To Do", Position: 1000},
	}}

	tasks := &fakeTasks{byID: map[uint]*models.Task{
		100: {ID: 100, ColumnID: 10, Title: "Task", Priority: models.PriorityMedium, Position: 1000},
	}}

	return &fixture{users: users, boards: boards, cols: cols, tasks: tasks, events: &fakeEvents{}}
}

// ---- tests ---------------------------------------------------------------

func TestBoardGetRejectsNonMember(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)

	if _, err := svc.Get(context.Background(), 3, 1); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outsider got %v, want ErrForbidden", err)
	}
	if _, err := svc.Get(context.Background(), 2, 1); err != nil {
		t.Fatalf("member got %v, want board", err)
	}
}

func TestBoardGetHidesMissingBoard(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)

	if _, err := svc.Get(context.Background(), 1, 999); !errors.Is(err, ErrBoardNotFound) {
		t.Fatalf("got %v, want ErrBoardNotFound", err)
	}
}

func TestBoardUpdateRequiresAdmin(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)

	if _, err := svc.Update(context.Background(), 2, 1, CreateBoardInput{Title: "Renamed"}); !errors.Is(err, ErrNotBoardAdmin) {
		t.Fatalf("member got %v, want ErrNotBoardAdmin", err)
	}
	if _, err := svc.Update(context.Background(), 1, 1, CreateBoardInput{Title: "Renamed"}); err != nil {
		t.Fatalf("admin got %v, want success", err)
	}
}

func TestAddMemberRequiresAdminAndValidatesTarget(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)
	ctx := context.Background()

	if _, err := svc.AddMember(ctx, 2, 1, "outsider@example.com"); !errors.Is(err, ErrNotBoardAdmin) {
		t.Fatalf("member invite got %v, want ErrNotBoardAdmin", err)
	}
	if _, err := svc.AddMember(ctx, 1, 1, "nobody@example.com"); !errors.Is(err, ErrMemberNotFound) {
		t.Fatalf("unknown email got %v, want ErrMemberNotFound", err)
	}
	if _, err := svc.AddMember(ctx, 1, 1, "member@example.com"); !errors.Is(err, ErrAlreadyMember) {
		t.Fatalf("duplicate invite got %v, want ErrAlreadyMember", err)
	}

	member, err := svc.AddMember(ctx, 1, 1, "outsider@example.com")
	if err != nil {
		t.Fatalf("admin invite failed: %v", err)
	}
	if member.Role != models.RoleMember {
		t.Fatalf("invited role = %q, want %q", member.Role, models.RoleMember)
	}
	if len(f.events.events) != 1 || f.events.events[0].Event != ws.EventMemberAdded {
		t.Fatalf("events = %+v, want one %s", f.events.events, ws.EventMemberAdded)
	}
}

func TestTaskMoveRejectsColumnFromAnotherBoard(t *testing.T) {
	f := newFixture()
	svc := NewTaskService(f.tasks, f.cols, f.boards, f.events)

	if _, err := svc.Move(context.Background(), 1, 100, 20, 1500); !errors.Is(err, ErrColumnBoardMismatch) {
		t.Fatalf("got %v, want ErrColumnBoardMismatch", err)
	}
}

func TestTaskMoveRequiresMembership(t *testing.T) {
	f := newFixture()
	svc := NewTaskService(f.tasks, f.cols, f.boards, f.events)

	if _, err := svc.Move(context.Background(), 3, 100, 10, 500); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outsider got %v, want ErrForbidden", err)
	}

	if _, err := svc.Move(context.Background(), 2, 100, 10, 500); err != nil {
		t.Fatalf("member got %v, want success", err)
	}
	if got := f.tasks.byID[100].Position; got != 500 {
		t.Fatalf("position = %v, want 500", got)
	}
}

func TestTaskUpdateRejectsAssigneeOutsideBoard(t *testing.T) {
	f := newFixture()
	svc := NewTaskService(f.tasks, f.cols, f.boards, f.events)
	outsider := uint(3)

	if _, err := svc.Update(context.Background(), 1, 100, UpdateTaskInput{AssigneeID: &outsider}); !errors.Is(err, ErrAssigneeNotMember) {
		t.Fatalf("got %v, want ErrAssigneeNotMember", err)
	}

	// Assignee 0 clears the field instead of assigning user 0.
	zero := uint(0)
	updated, err := svc.Update(context.Background(), 1, 100, UpdateTaskInput{AssigneeID: &zero})
	if err != nil {
		t.Fatalf("clear assignee failed: %v", err)
	}
	if updated.AssigneeID != nil {
		t.Fatalf("assignee = %v, want nil", updated.AssigneeID)
	}
}

func TestTaskCreateValidatesInput(t *testing.T) {
	f := newFixture()
	svc := NewTaskService(f.tasks, f.cols, f.boards, f.events)
	ctx := context.Background()

	if _, err := svc.Create(ctx, 1, 10, CreateTaskInput{Title: "   "}); !errors.Is(err, ErrTitleRequired) {
		t.Fatalf("blank title got %v, want ErrTitleRequired", err)
	}
	if _, err := svc.Create(ctx, 1, 10, CreateTaskInput{Title: "Task", Priority: "urgent"}); !errors.Is(err, ErrInvalidPrior) {
		t.Fatalf("bad priority got %v, want ErrInvalidPrior", err)
	}
	if _, err := svc.Create(ctx, 3, 10, CreateTaskInput{Title: "Task"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outsider got %v, want ErrForbidden", err)
	}
}

func TestUpdateMemberRoleRequiresAdminAndValidRole(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)
	ctx := context.Background()

	if _, err := svc.UpdateMemberRole(ctx, 2, 1, 2, models.RoleAdmin); !errors.Is(err, ErrNotBoardAdmin) {
		t.Fatalf("member promoting self got %v, want ErrNotBoardAdmin", err)
	}
	if _, err := svc.UpdateMemberRole(ctx, 1, 1, 2, "owner"); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("bad role got %v, want ErrInvalidRole", err)
	}
	if _, err := svc.UpdateMemberRole(ctx, 1, 1, 3, models.RoleAdmin); !errors.Is(err, ErrBoardMemberNotFound) {
		t.Fatalf("non-member got %v, want ErrBoardMemberNotFound", err)
	}
}

func TestUpdateMemberRolePromotesAndBroadcasts(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)

	member, err := svc.UpdateMemberRole(context.Background(), 1, 1, 2, "ADMIN")
	if err != nil {
		t.Fatalf("promote failed: %v", err)
	}
	if member.Role != models.RoleAdmin {
		t.Fatalf("role = %q, want %q", member.Role, models.RoleAdmin)
	}
	if member.User.Email != "member@example.com" {
		t.Fatalf("payload user = %+v, want the promoted user", member.User)
	}
	if got := f.boards.members[1][2].Role; got != models.RoleAdmin {
		t.Fatalf("stored role = %q, want admin", got)
	}
	if len(f.events.events) != 1 || f.events.events[0].Event != ws.EventMemberUpdated {
		t.Fatalf("events = %+v, want one %s", f.events.events, ws.EventMemberUpdated)
	}
}

func TestUpdateMemberRoleKeepsLastAdmin(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)

	// Board 2 has a single admin (user 3); demoting them would orphan the board.
	if _, err := svc.UpdateMemberRole(context.Background(), 3, 2, 3, models.RoleMember); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("got %v, want ErrLastAdmin", err)
	}
}

func TestRemoveMemberPermissions(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)
	ctx := context.Background()

	if err := svc.RemoveMember(ctx, 2, 1, 1); !errors.Is(err, ErrNotBoardAdmin) {
		t.Fatalf("member removing admin got %v, want ErrNotBoardAdmin", err)
	}
	if err := svc.RemoveMember(ctx, 3, 1, 2); !errors.Is(err, ErrForbidden) {
		t.Fatalf("outsider removing member got %v, want ErrForbidden", err)
	}
	if err := svc.RemoveMember(ctx, 1, 1, 3); !errors.Is(err, ErrBoardMemberNotFound) {
		t.Fatalf("removing non-member got %v, want ErrBoardMemberNotFound", err)
	}

	if err := svc.RemoveMember(ctx, 1, 1, 2); err != nil {
		t.Fatalf("admin removing member failed: %v", err)
	}
	if _, ok := f.boards.members[1][2]; ok {
		t.Fatal("member still present after removal")
	}
	if len(f.events.events) != 1 || f.events.events[0].Event != ws.EventMemberRemoved {
		t.Fatalf("events = %+v, want one %s", f.events.events, ws.EventMemberRemoved)
	}
	payload, ok := f.events.events[0].Payload.(map[string]uint)
	if !ok || payload["user_id"] != 2 || payload["board_id"] != 1 {
		t.Fatalf("payload = %#v, want board 1 / user 2", f.events.events[0].Payload)
	}
}

func TestMemberCanLeaveBoardButLastAdminCannot(t *testing.T) {
	f := newFixture()
	svc := NewBoardService(f.boards, f.users, f.events)
	ctx := context.Background()

	if err := svc.RemoveMember(ctx, 2, 1, 2); err != nil {
		t.Fatalf("member leaving failed: %v", err)
	}
	if _, ok := f.boards.members[1][2]; ok {
		t.Fatal("member still present after leaving")
	}

	if err := svc.RemoveMember(ctx, 3, 2, 3); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("last admin leaving got %v, want ErrLastAdmin", err)
	}
}
