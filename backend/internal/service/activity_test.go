package service

import (
	"context"
	"strings"
	"testing"

	"kanban/internal/models"
	"kanban/internal/ws"
)

type fakeActivities struct {
	items     []models.Activity
	createErr error
}

func (f *fakeActivities) Create(_ context.Context, activity *models.Activity) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.items = append(f.items, *activity)
	return nil
}

func (f *fakeActivities) ListByBoard(_ context.Context, boardID uint, limit int) ([]models.Activity, error) {
	out := make([]models.Activity, 0, limit)
	for _, item := range f.items {
		if item.BoardID == boardID {
			out = append(out, item)
		}
	}
	return out, nil
}

func TestRecordStoresAndBroadcasts(t *testing.T) {
	repo := &fakeActivities{}
	events := &fakeEvents{}
	svc := NewActivityService(repo, newFakeBoards(), events)

	svc.Record(context.Background(), 4, 7, ActionTaskMoved, "task", 11, "Ship it → Done")

	if len(repo.items) != 1 {
		t.Fatalf("stored = %d, want 1", len(repo.items))
	}
	stored := repo.items[0]
	if stored.BoardID != 4 || stored.ActorID != 7 || stored.EntityID != 11 {
		t.Fatalf("stored = %+v", stored)
	}
	if stored.Action != ActionTaskMoved {
		t.Fatalf("action = %q", stored.Action)
	}
	if len(events.events) != 1 {
		t.Fatalf("broadcasts = %d, want 1", len(events.events))
	}
	if events.events[0].Event != ws.EventActivity {
		t.Fatalf("event = %q", events.events[0].Event)
	}
	if events.events[0].SenderID != 7 {
		t.Fatalf("sender = %d, want 7", events.events[0].SenderID)
	}
}

// A failing insert must not surface to the caller and must not broadcast.
func TestRecordSwallowsInsertErrors(t *testing.T) {
	repo := &fakeActivities{createErr: context.Canceled}
	events := &fakeEvents{}
	svc := NewActivityService(repo, newFakeBoards(), events)

	svc.Record(context.Background(), 1, 1, ActionTaskCreated, "task", 1, "x")

	if len(events.events) != 0 {
		t.Fatalf("broadcasts = %d, want 0", len(events.events))
	}
}

func TestRecordTruncatesLongSummary(t *testing.T) {
	repo := &fakeActivities{}
	svc := NewActivityService(repo, newFakeBoards(), &fakeEvents{})

	svc.Record(context.Background(), 1, 1, ActionTaskUpdated, "task", 1, strings.Repeat("a", 500))

	if got := len([]rune(repo.items[0].Summary)); got != 200 {
		t.Fatalf("summary length = %d, want 200", got)
	}
}

func TestListRequiresMembership(t *testing.T) {
	boards := newFakeBoards()
	boards.addBoard(&models.Board{ID: 1, OwnerID: 1})
	boards.addMember(1, 1, models.RoleAdmin)

	repo := &fakeActivities{}
	svc := NewActivityService(repo, boards, &fakeEvents{})

	if _, err := svc.List(context.Background(), 2, 1, 10); err != ErrForbidden {
		t.Fatalf("outsider err = %v, want ErrForbidden", err)
	}
	if _, err := svc.List(context.Background(), 1, 1, 10); err != nil {
		t.Fatalf("member err = %v", err)
	}
}

// Nil recorders are ignored by the other services instead of panicking.
func TestRecordActivityNilRecorder(t *testing.T) {
	recordActivity(nil, context.Background(), 1, 1, ActionTaskCreated, "task", 1, "x")
}
